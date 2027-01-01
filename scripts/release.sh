#!/bin/bash
# scripts/release.sh - Release candidate build and verification script

set -euo pipefail

# Configuration
VERSION="${VERSION:-$(git describe --tags --always --dirty)}"
BUILD_ID="${BUILD_ID:-$(date +%Y%m%d%H%M%S)}"
GIT_SHA="${GIT_SHA:-$(git rev-parse HEAD)}"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log_info() { echo -e "${BLUE}[INFO]${NC} $*"; }
log_success() { echo -e "${GREEN}[SUCCESS]${NC} $*"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
log_error() { echo -e "${RED}[ERROR]${NC} $*"; }

# Directories
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BUILD_DIR="${REPO_ROOT}/build"
DIST_DIR="${BUILD_DIR}/dist"
ARTIFACTS_DIR="${BUILD_DIR}/artifacts"

cleanup() {
    log_info "Cleaning up..."
    if [[ -n "${SERVER_PID:-}" ]]; then
        kill "${SERVER_PID}" 2>/dev/null || true
    fi
}
trap cleanup EXIT

main() {
    log_info "Starting release build for version: ${VERSION}"
    log_info "Build ID: ${BUILD_ID}"
    log_info "Git SHA: ${GIT_SHA}"

    # Create build directories
    mkdir -p "${DIST_DIR}" "${ARTIFACTS_DIR}"

    # Step 1: Run all tests
    log_info "Step 1/8: Running full test suite..."
    run_tests

    # Step 2: Run security scans
    log_info "Step 2/8: Running security scans..."
    run_security_scans

    # Step 3: Run performance benchmarks
    log_info "Step 3/8: Running performance benchmarks..."
    run_performance_benchmarks

    # Step 4: Run memory budget validation
    log_info "Step 4/8: Running memory budget validation..."
    run_memory_validation

    # Step 5: Build Go binary
    log_info "Step 5/8: Building Go binary..."
    build_go_binary

    # Step 6: Build frontend assets
    log_info "Step 6/8: Building frontend assets..."
    build_frontend

    # Step 7: Create distribution packages
    log_info "Step 7/8: Creating distribution packages..."
    create_packages

    # Step 8: Generate SBOM and checksums
    log_info "Step 8/8: Generating SBOM and checksums..."
    generate_artifacts

    log_success "Release build completed successfully!"
    log_info "Artifacts available in: ${ARTIFACTS_DIR}"
    ls -la "${ARTIFACTS_DIR}"
}

run_tests() {
    cd "${REPO_ROOT}"

    # Unit tests with race detector
    go test -race -count=1 ./... 2>&1 | tee "${BUILD_DIR}/test-results.txt"

    # Check for test failures
    if grep -qE "^(--- FAIL|FAIL[[:space:]])" "${BUILD_DIR}/test-results.txt"; then
        log_error "Tests failed!"
        exit 1
    fi

    log_success "All tests passed"
}

run_security_scans() {
    cd "${REPO_ROOT}"

    # govulncheck
    log_info "Running govulncheck..."
    if command -v govulncheck &> /dev/null; then
        govulncheck ./... 2>&1 | tee "${BUILD_DIR}/govulncheck.txt"
    else
        log_error "govulncheck not installed; install a pinned version before releasing."
        exit 1
    fi

    # gosec
    log_info "Running gosec..."
    if command -v gosec &> /dev/null; then
        gosec ./... 2>&1 | tee "${BUILD_DIR}/gosec.txt"
    else
        log_error "gosec not installed; install a pinned version before releasing."
        exit 1
    fi

    # gitleaks
    log_info "Running gitleaks..."
    if command -v gitleaks &> /dev/null; then
        gitleaks detect --source . --verbose 2>&1 | tee "${BUILD_DIR}/gitleaks.txt"
    else
        log_warn "gitleaks not installed, skipping secret scan"
    fi

    # Static analysis
    log_info "Running staticcheck..."
    if command -v staticcheck &> /dev/null; then
        staticcheck ./... 2>&1 | tee "${BUILD_DIR}/staticcheck.txt"
    else
        log_error "staticcheck not installed; install a pinned version before releasing."
        exit 1
    fi

    log_success "Security scans completed"
}

run_performance_benchmarks() {
    cd "${REPO_ROOT}"

    # Build the application first
    go build -o "${BUILD_DIR}/crm" ./cmd/crm

    # Start the server in background
    "${BUILD_DIR}/crm" &
    SERVER_PID=$!
    sleep 5

    # Run load tests with hey
    if command -v hey &> /dev/null; then
        log_info "Running load tests..."
        hey -n 1000 -c 20 http://localhost:8080/health > "${BUILD_DIR}/bench_health.txt" 2>&1
        hey -n 1000 -c 20 http://localhost:8080/api/v1/companies > "${BUILD_DIR}/bench_companies.txt" 2>&1
        hey -n 1000 -c 20 http://localhost:8080/api/v1/contacts > "${BUILD_DIR}/bench_contacts.txt" 2>&1
        hey -n 500 -c 10 "http://localhost:8080/api/v1/search?q=test" > "${BUILD_DIR}/bench_search.txt" 2>&1
        hey -n 500 -c 10 http://localhost:8080/api/v1/dashboard/metrics > "${BUILD_DIR}/bench_dashboard.txt" 2>&1
    else
        log_warn "hey not installed, skipping load tests"
    fi

    # Stop server
    kill ${SERVER_PID} 2>/dev/null || true
    wait ${SERVER_PID} 2>/dev/null || true

    log_success "Performance benchmarks completed"
}

run_memory_validation() {
    cd "${REPO_ROOT}"

    # Run memory tests
    go test -v -run "TestMemory" ./internal/memtrack/... 2>&1 | tee "${BUILD_DIR}/memory-tests.txt"

    # Check memory budget
    go test -v -run "TestMemoryBudget" ./internal/memtrack/... 2>&1 | tee -a "${BUILD_DIR}/memory-tests.txt"

    log_success "Memory validation completed"
}

build_go_binary() {
    cd "${REPO_ROOT}"

    # Build flags for reproducible builds. The version variables live in
    # package main (cmd/crm); cmd/crm applies them only when the corresponding
    # CRM_* runtime env vars are unset.
    LDFLAGS="-X 'main.version=${VERSION}' \
             -X 'main.buildID=${BUILD_ID}' \
             -X 'main.gitSHA=${GIT_SHA}' \
             -s -w"

    # Build for multiple architectures (pure-Go modernc.org/sqlite needs no CGO)
    for arch in amd64 arm64; do
        log_info "Building for linux/${arch}..."
        GOOS=linux GOARCH=${arch} CGO_ENABLED=0 \
            go build -trimpath -ldflags="${LDFLAGS}" \
            -o "${DIST_DIR}/crm-linux-${arch}" ./cmd/crm
        GOOS=linux GOARCH=${arch} CGO_ENABLED=0 \
            go build -trimpath \
            -o "${DIST_DIR}/torq-updater-linux-${arch}" ./cmd/updater

        # Verify binary
        file "${DIST_DIR}/crm-linux-${arch}"
    done

    # Also build for current platform
    log_info "Building for current platform..."
    go build -trimpath -ldflags="${LDFLAGS}" -o "${DIST_DIR}/crm" ./cmd/crm

    log_success "Go binary built successfully"
}

build_frontend() {
    cd "${REPO_ROOT}/web"

    # Install dependencies
    log_info "Installing frontend dependencies..."
    npm ci 2>&1 | tee "${BUILD_DIR}/npm-install.txt"

    # Verify and build production frontend
    log_info "Typechecking and linting frontend..."
    npm run typecheck
    npm run lint
    log_info "Building production frontend..."
    npm run build 2>&1 | tee "${BUILD_DIR}/npm-build.txt"

    # Copy to web/dist (matches internal/app/app.go static root)
    rm -rf "${DIST_DIR}/web/dist"
    mkdir -p "${DIST_DIR}/web/dist"
    cp -r dist/* "${DIST_DIR}/web/dist/"

    log_success "Frontend built successfully"
}

create_packages() {
    cd "${REPO_ROOT}"

    for arch in amd64 arm64; do
        RELEASE_DIR="${DIST_DIR}/crm-${VERSION}-linux-${arch}"
        rm -rf "${RELEASE_DIR}"
        mkdir -p "${RELEASE_DIR}/web/dist"

        cp "${DIST_DIR}/crm-linux-${arch}" "${RELEASE_DIR}/crm"
        cp -r "${DIST_DIR}/web/dist/"* "${RELEASE_DIR}/web/dist/"
        [ -f ".env.example" ] && cp .env.example "${RELEASE_DIR}/"
        for doc in README.md CHANGELOG.md LICENSE; do
            [ -f "${doc}" ] && cp "${doc}" "${RELEASE_DIR}/"
        done

        log_info "Creating tar.gz package for linux/${arch}..."
        tar -czf "${ARTIFACTS_DIR}/crm-${VERSION}-linux-${arch}.tar.gz" -C "${DIST_DIR}" "crm-${VERSION}-linux-${arch}"

        log_info "Creating zip package for linux/${arch}..."
        (cd "${DIST_DIR}" && zip -rq "${ARTIFACTS_DIR}/crm-${VERSION}-linux-${arch}.zip" "crm-${VERSION}-linux-${arch}")
    done

    # Create Docker images
    log_info "Building Docker images..."
    build_docker_images

    log_success "Packages created successfully"
}

build_docker_images() {
    cd "${REPO_ROOT}"

    # Build local single-platform Docker image so --load and docker save work cleanly.
    local arch
    arch="$(uname -m)"
    case "${arch}" in
        x86_64) arch="amd64" ;;
        aarch64|arm64) arch="arm64" ;;
    esac
    docker buildx build \
        --platform "linux/${arch}" \
        --build-arg "VERSION=${VERSION}" \
        --build-arg "BUILD_ID=${BUILD_ID}" \
        --build-arg "GIT_SHA=${GIT_SHA}" \
        --tag "crm:${VERSION}" \
        --tag "crm:latest" \
        --load \
        . 2>&1 | tee "${BUILD_DIR}/docker-build.txt"

    # Save Docker images
    docker save "crm:${VERSION}" | gzip > "${ARTIFACTS_DIR}/crm-${VERSION}.docker.tar.gz"
    docker save "crm:latest" | gzip > "${ARTIFACTS_DIR}/crm-latest.docker.tar.gz"
}

generate_artifacts() {
    cd "${REPO_ROOT}"

    # Generate SBOM
    log_info "Generating SBOM..."
    if command -v syft &> /dev/null; then
        syft "crm:${VERSION}" -o spdx-json > "${ARTIFACTS_DIR}/sbom-${VERSION}.spdx.json"
        syft "crm:${VERSION}" -o cyclonedx-json > "${ARTIFACTS_DIR}/sbom-${VERSION}.cyclonedx.json"
    else
        log_warn "syft not installed, skipping SBOM generation"
    fi

    # Generate checksums (exclude checksums file itself)
    log_info "Generating checksums..."
    local tmp_sums
    tmp_sums="$(mktemp)"
    (cd "${ARTIFACTS_DIR}" && find . -maxdepth 1 -type f ! -name "checksums-*.txt" -exec sha256sum {} + > "${tmp_sums}")
    mv "${tmp_sums}" "${ARTIFACTS_DIR}/checksums-${VERSION}.txt"

    # Sign artifacts (if cosign available)
    if command -v cosign &> /dev/null && [ -n "${COSIGN_PRIVATE_KEY:-}" ]; then
        log_info "Signing artifacts with cosign..."
        for artifact in "${ARTIFACTS_DIR}"/*; do
            if [[ -f "${artifact}" && ! "${artifact}" =~ \.(sig|pem|crt)$ ]]; then
                cosign sign-blob --yes "${artifact}" --output-signature "${artifact}.sig" --output-certificate "${artifact}.crt"
            fi
        done
    else
        log_warn "cosign not available or COSIGN_PRIVATE_KEY not set, skipping signing"
    fi

    # Create release manifest in a temp file so it does not hash itself.
    manifest_tmp="$(mktemp)"
    cat > "${manifest_tmp}" <<EOF
{
    "version": "${VERSION}",
    "build_id": "${BUILD_ID}",
    "git_sha": "${GIT_SHA}",
    "go_version": "$(go version | awk '{print $3}')",
    "build_date": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
    "artifacts": [
EOF

    first=1
    for artifact in "${ARTIFACTS_DIR}"/*; do
        if [[ -f "${artifact}" ]]; then
            filename=$(basename "${artifact}")
            sha256=$(sha256sum "${artifact}" | awk '{print $1}')
            size=$(wc -c < "${artifact}" | tr -d ' ')
            if [[ "${first}" -eq 0 ]]; then
                echo "," >> "${manifest_tmp}"
            fi
            first=0
            cat >> "${manifest_tmp}" <<EOF
        {
            "name": "${filename}",
            "sha256": "${sha256}",
            "size_bytes": ${size}
        }
EOF
        fi
    done
    echo "" >> "${manifest_tmp}"
    echo "    ]" >> "${manifest_tmp}"
    echo "}" >> "${manifest_tmp}"
    mv "${manifest_tmp}" "${ARTIFACTS_DIR}/release-manifest-${VERSION}.json"

    log_success "Artifacts generated successfully"
}

# Run main function
main "$@"