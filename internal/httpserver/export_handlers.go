// Package httpserver — REST handlers for CSV export/import per entity.
package httpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"crm.local/internal/jsonutil"
	"crm.local/internal/model"
	"crm.local/internal/permissions"
	"crm.local/internal/repository"
	"crm.local/internal/service/calendar"
	"crm.local/internal/service/companies"
	"crm.local/internal/service/contacts"
	"crm.local/internal/service/deals"
	"crm.local/internal/service/leads"
	"crm.local/internal/service/projects"
	"crm.local/internal/service/tasks"
)

// ExportHandler wraps the CSV export/import logic for one entity type.
type ExportHandler struct {
	svcName  string
	listFn   func(ctx context.Context, actor permissions.AuthContext) ([]any, error)
	createFn func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error
	fields   []string
}

// NewExportHandler returns a handler for export/import of one entity type.
func NewExportHandler(
	svcName string,
	listFn func(ctx context.Context, actor permissions.AuthContext) ([]any, error),
	createFn func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error,
	fields []string,
) *ExportHandler {
	return &ExportHandler{svcName: svcName, listFn: listFn, createFn: createFn, fields: fields}
}

// ExportCSV streams all rows of this entity as CSV.
func (h *ExportHandler) ExportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if actor.ActorType != "user" {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "export requires a human user session")
		return
	}
	rows, err := h.listFn(r.Context(), actor)
	if err != nil {
		if writeKnownServiceError(w, err) {
			return
		}
		jsonutil.Error(w, http.StatusInternalServerError, "internal_error", "failed to export records")
		return
	}
	if len(rows) >= 100000 {
		w.Header().Set("X-Export-Truncated", "true")
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s-%s.csv\"", h.svcName, time.Now().UTC().Format("20060102-150405")))
	cw := csv.NewWriter(w)
	defer cw.Flush()
	if err := cw.Write(h.fields); err != nil {
		return
	}
	for _, row := range rows {
		m, err := structToMap(row)
		if err != nil {
			continue
		}
		record := make([]string, len(h.fields))
		for i, field := range h.fields {
			v := m[field]
			if v == nil {
				record[i] = ""
				continue
			}
			switch val := v.(type) {
			case []any:
				parts := make([]string, 0, len(val))
				for _, item := range val {
					parts = append(parts, fmt.Sprintf("%v", item))
				}
				record[i] = spreadsheetSafeCSVCell(strings.Join(parts, ","))
			case map[string]any:
				b, _ := json.Marshal(val)
				record[i] = spreadsheetSafeCSVCell(string(b))
			default:
				record[i] = spreadsheetSafeCSVCell(fmt.Sprintf("%v", v))
			}
		}
		if err := cw.Write(record); err != nil {
			return
		}
	}
}

// spreadsheetSafeCSVCell prevents untrusted CRM text from being interpreted as
// a formula when a CSV export is opened in spreadsheet software.
func spreadsheetSafeCSVCell(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n\v\f")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '@':
		return "'" + value
	case '+', '-':
		// Keep numeric values usable in spreadsheets while neutralizing formula
		// expressions such as +HYPERLINK(...) and -cmd|'...'.
		if _, err := strconv.ParseFloat(trimmed, 64); err != nil {
			return "'" + value
		}
	}
	return value
}

// unescapeSpreadsheetCSVCell strips the single-quote formula guard added by ExportCSV.
func unescapeSpreadsheetCSVCell(value string) string {
	if len(value) >= 2 && value[0] == '\'' {
		trimmed := strings.TrimLeft(value[1:], " \t\r\n\v\f")
		if trimmed != "" && (trimmed[0] == '=' || trimmed[0] == '@' || trimmed[0] == '+' || trimmed[0] == '-') {
			return value[1:]
		}
	}
	return value
}

// ImportCSV reads a CSV upload and creates each row via the service.
func (h *ExportHandler) ImportCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonutil.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		return
	}
	actor := getAuth(r)
	if actor.ActorType != "user" {
		jsonutil.Error(w, http.StatusForbidden, "forbidden", "import requires a human user session")
		return
	}
	// Parse multipart form with explicit HTTP body cap (max 25 MiB).
	r.Body = http.MaxBytesReader(w, r.Body, 25<<20)
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", "multipart form parse failed (max 25 MiB)")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_body", "missing 'file' field")
		return
	}
	defer file.Close()
	// Basic validation: must end in .csv
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".csv") {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_file", "file must be a CSV (.csv)")
		return
	}
	// Read and parse CSV
	reader := bufio.NewReader(file)
	if prefix, err := reader.Peek(3); err == nil && bytes.Equal(prefix, []byte{0xEF, 0xBB, 0xBF}) {
		_, _ = reader.Discard(3)
	}
	cr := csv.NewReader(reader)
	headerRow, err := cr.Read()
	if err != nil {
		jsonutil.Error(w, http.StatusBadRequest, "invalid_csv", "cannot read CSV header: "+err.Error())
		return
	}
	// Map the uploaded columns by their normalized names. Users often import
	// files exported from the CRM, whose headers use readable labels like
	// "first name" rather than API field names like "first_name".
	headerFields := make([]string, len(headerRow))
	seenFields := make(map[string]struct{}, len(headerRow))
	for i, name := range headerRow {
		field := normalizeCSVField(name)
		if field == "" {
			jsonutil.Error(w, http.StatusBadRequest, "invalid_csv", fmt.Sprintf("column %d has an empty header", i+1))
			return
		}
		if _, exists := seenFields[field]; exists {
			jsonutil.Error(w, http.StatusBadRequest, "invalid_csv", fmt.Sprintf("duplicate column: %s", field))
			return
		}
		seenFields[field] = struct{}{}
		headerFields[i] = field
	}
	const maxImportRows = 50000
	type pendingCSVRow struct {
		rowNum int
		data   map[string]any
	}
	var pending []pendingCSVRow
	var imported, skipped int
	var rowErrors []string
	var lastErr error
	rowNumber := 1
	for {
		record, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			lastErr = fmt.Errorf("CSV row %d parse error: %w", rowNumber+1, err)
			if len(rowErrors) < 10 {
				rowErrors = append(rowErrors, lastErr.Error())
			}
			break
		}
		rowNumber++
		if rowNumber-1 > maxImportRows {
			lastErr = fmt.Errorf("CSV exceeds maximum of %d rows", maxImportRows)
			if len(rowErrors) < 10 {
				rowErrors = append(rowErrors, lastErr.Error())
			}
			break
		}
		row := make(map[string]any)
		blank := true
		for i, field := range headerFields {
			if i < len(record) {
				cleaned := unescapeSpreadsheetCSVCell(record[i])
				row[field] = cleaned
				if strings.TrimSpace(cleaned) != "" {
					blank = false
				}
			}
		}
		if blank {
			continue
		}
		if err := validateCSVCells(headerFields, record); err != nil {
			lastErr = fmt.Errorf("CSV row %d validation error: %w", rowNumber, err)
			if len(rowErrors) < 10 {
				rowErrors = append(rowErrors, lastErr.Error())
			}
			skipped++
			continue
		}
		pending = append(pending, pendingCSVRow{rowNum: rowNumber, data: row})
	}
	// Abort before writing any row if parsing or cell validation failed.
	if lastErr == nil {
		for _, item := range pending {
			if err := h.createFn(r.Context(), actor, item.data); err != nil {
				lastErr = fmt.Errorf("failed to create row %d: %w", item.rowNum, err)
				if len(rowErrors) < 10 {
					rowErrors = append(rowErrors, lastErr.Error())
				}
				skipped++
				continue
			}
			imported++
		}
	}
	if lastErr != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":    "import_failed",
				"message": fmt.Sprintf("imported %d, skipped %d: %v", imported, skipped, lastErr),
				"details": rowErrors,
			},
			"imported": imported,
			"skipped":  skipped,
		})
		return
	}
	jsonutil.Write(w, http.StatusOK, map[string]any{
		"imported": imported,
		"skipped":  skipped,
	})
}

// Helper: convert struct to map via JSON round-trip.
func structToMap(s any) (map[string]any, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func collectExportPages[T any](fetch func(limit, offset int) (repository.Page[T], error)) ([]any, error) {
	const maxExportRows = 100000
	var out []any
	for offset := 0; offset < maxExportRows; {
		page, err := fetch(repository.MaxLimit, offset)
		if err != nil {
			return nil, err
		}
		if len(page.Items) == 0 {
			break
		}
		for _, v := range page.Items {
			out = append(out, v)
		}
		offset += len(page.Items)
		if offset >= page.Total {
			break
		}
	}
	return out, nil
}

// --- Constructors for each entity ---

func NewCompaniesExportHandler(companySvc *companies.Service) *ExportHandler {
	return NewExportHandler(
		"companies",
		func(ctx context.Context, actor permissions.AuthContext) ([]any, error) {
			return collectExportPages(func(limit, offset int) (repository.Page[model.Company], error) {
				return companySvc.List(ctx, actor, companies.ListInput{WorkspaceID: actor.WorkspaceID, Limit: limit, Offset: offset})
			})
		},
		func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error {
			_, err := companySvc.Create(ctx, actor, companies.CreateInput{
				Name:     getString(row, "name"),
				Domain:   getString(row, "domain"),
				Industry: getString(row, "industry"),
				SizeBand: getString(row, "size_band"),
				Website:  getString(row, "website"),
				Phone:    getString(row, "phone"),
				Email:    getString(row, "email"),
				Address:  getString(row, "address"),
				IsClient: getBool(row, "is_client"),
				Status:   getString(row, "status"),
				OwnerID:  getString(row, "owner_id"),
				Tags:     getSlice(row, "tags"),
				Notes:    getString(row, "notes"),
			})
			return err
		},
		[]string{"name", "domain", "industry", "size_band", "website", "phone", "email", "address", "is_client", "status", "owner_id", "tags", "notes"},
	)
}

func NewContactsExportHandler(contactSvc *contacts.Service) *ExportHandler {
	return NewExportHandler(
		"contacts",
		func(ctx context.Context, actor permissions.AuthContext) ([]any, error) {
			return collectExportPages(func(limit, offset int) (repository.Page[model.Contact], error) {
				return contactSvc.List(ctx, actor, contacts.ListInput{WorkspaceID: actor.WorkspaceID, Limit: limit, Offset: offset})
			})
		},
		func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error {
			_, err := contactSvc.Create(ctx, actor, contacts.CreateInput{
				FirstName: getString(row, "first_name"),
				LastName:  getString(row, "last_name"),
				Email:     getString(row, "email"),
				Phone:     getString(row, "phone"),
				JobTitle:  getString(row, "job_title"),
				CompanyID: getString(row, "company_id"),
				OwnerID:   getString(row, "owner_id"),
				Status:    getString(row, "status"),
				Tags:      getSlice(row, "tags"),
				Notes:     getString(row, "notes"),
			})
			return err
		},
		[]string{"first_name", "last_name", "email", "phone", "job_title", "company_id", "owner_id", "status", "tags", "notes"},
	)
}

func NewLeadsExportHandler(leadSvc *leads.Service) *ExportHandler {
	return NewExportHandler(
		"leads",
		func(ctx context.Context, actor permissions.AuthContext) ([]any, error) {
			return collectExportPages(func(limit, offset int) (repository.Page[model.Lead], error) {
				return leadSvc.List(ctx, actor, leads.ListInput{WorkspaceID: actor.WorkspaceID, Limit: limit, Offset: offset})
			})
		},
		func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error {
			_, err := leadSvc.Create(ctx, actor, leads.CreateInput{
				DisplayName:    getString(row, "display_name"),
				FirstName:      getString(row, "first_name"),
				LastName:       getString(row, "last_name"),
				Email:          getString(row, "email"),
				Phone:          getString(row, "phone"),
				CompanyName:    getString(row, "company_name"),
				CompanyID:      getString(row, "company_id"),
				JobTitle:       getString(row, "job_title"),
				Status:         getString(row, "status"),
				Source:         getString(row, "source"),
				OwnerID:        getString(row, "owner_id"),
				Priority:       getString(row, "priority"),
				EstimatedValue: getInt64Ptr(row, "estimated_value"),
				Currency:       getString(row, "currency"),
				LeadScore:      getIntPtr(row, "lead_score"),
				ExpectedClose:  getString(row, "expected_close"),
				FollowUpDate:   getString(row, "follow_up_date"),
				Tags:           getSlice(row, "tags"),
				Description:    getString(row, "description"),
				Qualification:  getString(row, "qualification"),
			})
			return err
		},
		[]string{"display_name", "first_name", "last_name", "email", "phone", "company_name", "company_id", "job_title", "status", "source", "owner_id", "priority", "estimated_value", "currency", "lead_score", "expected_close", "follow_up_date", "tags", "description", "qualification"},
	)
}

func NewDealsExportHandler(dealSvc *deals.Service) *ExportHandler {
	return NewExportHandler(
		"deals",
		func(ctx context.Context, actor permissions.AuthContext) ([]any, error) {
			return collectExportPages(func(limit, offset int) (repository.Page[model.Deal], error) {
				return dealSvc.List(ctx, actor, deals.ListInput{WorkspaceID: actor.WorkspaceID, Limit: limit, Offset: offset})
			})
		},
		func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error {
			_, err := dealSvc.Create(ctx, actor, deals.CreateInput{
				Name:             getString(row, "name"),
				PipelineID:       getString(row, "pipeline_id"),
				StageID:          getString(row, "stage_id"),
				Amount:           getInt64Ptr(row, "amount"),
				Currency:         getString(row, "currency"),
				Probability:      getInt(row, "probability"),
				ExpectedClose:    getString(row, "expected_close"),
				CompanyID:        getString(row, "company_id"),
				PrimaryContactID: getString(row, "primary_contact_id"),
				LeadID:           getString(row, "lead_id"),
				OwnerID:          getString(row, "owner_id"),
				Source:           getString(row, "source"),
				Description:      getString(row, "description"),
				LostReason:       getString(row, "lost_reason"),
			})
			return err
		},
		[]string{"name", "pipeline_id", "stage_id", "amount", "currency", "probability", "expected_close", "company_id", "primary_contact_id", "lead_id", "owner_id", "source", "description", "lost_reason"},
	)
}

func NewTasksExportHandler(taskSvc *tasks.Service) *ExportHandler {
	return NewExportHandler(
		"tasks",
		func(ctx context.Context, actor permissions.AuthContext) ([]any, error) {
			return collectExportPages(func(limit, offset int) (repository.Page[model.Task], error) {
				return taskSvc.List(ctx, actor, tasks.ListInput{WorkspaceID: actor.WorkspaceID, Limit: limit, Offset: offset})
			})
		},
		func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error {
			_, err := taskSvc.Create(ctx, actor, tasks.CreateInput{
				Title:       getString(row, "title"),
				Description: getString(row, "description"),
				Status:      getString(row, "status"),
				Priority:    getString(row, "priority"),
				DueDate:     getString(row, "due_date"),
				AssigneeID:  getString(row, "assignee_id"),
				RelatedType: getString(row, "related_type"),
				RelatedID:   getString(row, "related_id"),
				ProjectID:   getString(row, "project_id"),
			})
			return err
		},
		[]string{"title", "description", "status", "priority", "due_date", "assignee_id", "related_type", "related_id", "project_id"},
	)
}

func NewProjectsExportHandler(projectSvc *projects.Service) *ExportHandler {
	return NewExportHandler(
		"projects",
		func(ctx context.Context, actor permissions.AuthContext) ([]any, error) {
			return collectExportPages(func(limit, offset int) (repository.Page[model.Project], error) {
				return projectSvc.List(ctx, actor, projects.ListInput{WorkspaceID: actor.WorkspaceID, Limit: limit, Offset: offset})
			})
		},
		func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error {
			_, err := projectSvc.Create(ctx, actor, projects.CreateInput{
				Name:        getString(row, "name"),
				Description: getString(row, "description"),
				Status:      getString(row, "status"),
				Priority:    getString(row, "priority"),
				OwnerID:     getString(row, "owner_id"),
				CompanyID:   getString(row, "company_id"),
				StartDate:   getString(row, "start_date"),
				EndDate:     getString(row, "end_date"),
				Progress:    getInt(row, "progress"),
			})
			return err
		},
		[]string{"name", "description", "status", "priority", "owner_id", "company_id", "start_date", "end_date", "progress"},
	)
}

func NewCalendarExportHandler(calendarSvc *calendar.Service) *ExportHandler {
	return NewExportHandler(
		"calendar",
		func(ctx context.Context, actor permissions.AuthContext) ([]any, error) {
			return collectExportPages(func(limit, offset int) (repository.Page[model.CalendarEvent], error) {
				return calendarSvc.List(ctx, actor, calendar.ListInput{WorkspaceID: actor.WorkspaceID, Limit: limit, Offset: offset})
			})
		},
		func(ctx context.Context, actor permissions.AuthContext, row map[string]any) error {
			_, err := calendarSvc.Create(ctx, actor, calendar.CreateInput{
				Title:       getString(row, "title"),
				Description: getString(row, "description"),
				StartTime:   getString(row, "start_time"),
				EndTime:     getString(row, "end_time"),
				AllDay:      getBool(row, "all_day"),
				Location:    getString(row, "location"),
				MeetingURL:  getString(row, "meeting_url"),
				AttendeeIDs: getSlice(row, "attendee_ids"),
				RelatedType: getString(row, "related_type"),
				RelatedID:   getString(row, "related_id"),
				Status:      getString(row, "status"),
			})
			return err
		},
		[]string{"title", "description", "start_time", "end_time", "all_day", "location", "meeting_url", "attendee_ids", "related_type", "related_id", "status"},
	)
}

func normalizeCSVField(name string) string {
	name = strings.TrimPrefix(name, "\ufeff")
	name = strings.ToLower(strings.TrimSpace(name))
	var normalized strings.Builder
	separator := false
	for _, char := range name {
		if unicode.IsLetter(char) || unicode.IsDigit(char) {
			if separator && normalized.Len() > 0 {
				normalized.WriteByte('_')
			}
			separator = false
			normalized.WriteRune(char)
		} else {
			separator = true
		}
	}
	return strings.Trim(normalized.String(), "_")
}

// Helper functions for extracting values from row maps.
func getString(row map[string]any, field string) string {
	if v, ok := row[field]; ok && v != nil {
		return fmt.Sprintf("%v", v)
	}
	return ""
}

func validateCSVCells(headers []string, record []string) error {
	intCols := map[string]bool{"amount": true, "estimated_value": true, "lead_score": true, "probability": true}
	boolCols := map[string]bool{"is_client": true, "all_day": true, "enabled": true}
	for i, field := range headers {
		if i >= len(record) {
			continue
		}
		raw := strings.TrimSpace(unescapeSpreadsheetCSVCell(record[i]))
		if raw == "" {
			continue
		}
		if intCols[field] {
			if _, err := strconv.ParseInt(raw, 10, 64); err != nil {
				return fmt.Errorf("column %q expects an integer, got %q", field, raw)
			}
		} else if boolCols[field] {
			if _, err := strconv.ParseBool(raw); err != nil {
				return fmt.Errorf("column %q expects a boolean, got %q", field, raw)
			}
		}
	}
	return nil
}

func getIntPtr(row map[string]any, field string) *int {
	value := strings.TrimSpace(getString(row, field))
	if value == "" {
		return nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return nil
	}
	return &parsed
}

func getInt64Ptr(row map[string]any, field string) *int64 {
	value := strings.TrimSpace(getString(row, field))
	if value == "" {
		return nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func getBool(row map[string]any, field string) bool {
	if v, ok := row[field]; ok {
		switch val := v.(type) {
		case bool:
			return val
		case string:
			b, _ := strconv.ParseBool(val)
			return b
		}
	}
	return false
}

func getInt(row map[string]any, field string) int {
	if v, ok := row[field]; ok {
		switch val := v.(type) {
		case int:
			return val
		case int64:
			return int(val)
		case float64:
			return int(val)
		case string:
			n, _ := strconv.Atoi(val)
			return n
		}
	}
	return 0
}

func getSlice(row map[string]any, field string) []string {
	if v, ok := row[field]; ok {
		switch val := v.(type) {
		case []string:
			return val
		case []any:
			out := make([]string, 0, len(val))
			for _, item := range val {
				if s := strings.TrimSpace(fmt.Sprintf("%v", item)); s != "" {
					out = append(out, s)
				}
			}
			return out
		case string:
			// Comma-separated
			parts := strings.Split(val, ",")
			out := make([]string, 0, len(parts))
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if p != "" {
					out = append(out, p)
				}
			}
			return out
		}
	}
	return nil
}
