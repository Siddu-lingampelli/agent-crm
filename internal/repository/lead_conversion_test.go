package repository

import (
	"context"
	"crm.local/internal/db"
	"crm.local/internal/model"
	"path/filepath"
	"testing"
	"time"
)

func TestLeadConversionIsAtomicAndCreatesRelations(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.Config{Path: filepath.Join(t.TempDir(), "conversion.db"), MaxOpenConns: 1, MaxIdleConns: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	now := time.Now().UTC()
	if _, err := database.SQL().ExecContext(ctx, "INSERT INTO workspaces(id,name,created_at) VALUES('one','One',?)", now); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL().ExecContext(ctx, "INSERT INTO pipelines(id,workspace_id,name,is_default,created_at,updated_at) VALUES('sales','one','Sales',1,?,?)", now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := database.SQL().ExecContext(ctx, "INSERT INTO pipeline_stages(id,pipeline_id,name,position,probability,category,created_at) VALUES('open','sales','Open',1,25,'open',?)", now); err != nil {
		t.Fatal(err)
	}
	repo := NewLeadRepository(database.SQL())
	if err := repo.Create(ctx, &model.Lead{ID: "lead", WorkspaceID: "one", DisplayName: "Test Person", CompanyName: "Test Company", Email: "person@example.com", Status: "new", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := repo.ConvertWithRelations(ctx, "one", "owner", "lead", LeadConversion{DealName: "Invalid deal", PipelineID: "sales", StageID: "invalid"}); err == nil {
		t.Fatal("invalid stage accepted")
	}
	var count int
	if err := database.SQL().QueryRow("SELECT COUNT(*) FROM companies WHERE workspace_id='one'").Scan(&count); err != nil || count != 0 {
		t.Fatal("failed conversion left a company")
	}
	if err := database.SQL().QueryRow("SELECT COUNT(*) FROM contacts WHERE workspace_id='one'").Scan(&count); err != nil || count != 0 {
		t.Fatal("failed conversion left a contact")
	}
	lead, err := repo.Get(ctx, "lead")
	if err != nil || lead.Status != "new" {
		t.Fatal("failed conversion changed lead status")
	}
	var contactID, dealID string
	lead, contactID, dealID, err = repo.ConvertWithRelations(ctx, "one", "owner", "lead", LeadConversion{DealName: "New deal", Amount: 10000, Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	if lead.Status != "converted" || lead.CompanyID == "" || contactID == "" || dealID == "" {
		t.Fatal("conversion was not persisted")
	}
	if err := database.SQL().QueryRow("SELECT COUNT(*) FROM deals d JOIN contacts c ON c.id=d.primary_contact_id JOIN companies co ON co.id=d.company_id WHERE d.lead_id='lead' AND d.workspace_id='one' AND c.company_id=co.id").Scan(&count); err != nil || count != 1 {
		t.Fatalf("missing conversion relationships: %d %v", count, err)
	}
	// Verify converted records scan back cleanly through their repositories (regression for C-01 NULL scans).
	companyRepo := NewCompanyRepository(database.SQL())
	contactRepo := NewContactRepository(database.SQL())
	dealRepo := NewDealRepository(database.SQL())
	if co, err := companyRepo.Get(ctx, lead.CompanyID); err != nil || co == nil {
		t.Fatalf("companyRepo.Get failed after conversion: %v %+v", err, co)
	}
	contactsPage, err := contactRepo.List(ctx, ContactListOptions{WorkspaceID: "one", Limit: 10})
	if err != nil || len(contactsPage.Items) != 1 {
		t.Fatalf("contactRepo.List failed after conversion: %v len=%d", err, len(contactsPage.Items))
	}
	if ct, err := contactRepo.Get(ctx, contactID); err != nil || ct == nil || ct.ID != contactsPage.Items[0].ID {
		t.Fatalf("contactRepo.Get failed after conversion: %v %+v", err, ct)
	}
	dealsPage, err := dealRepo.List(ctx, DealListOptions{WorkspaceID: "one", Limit: 10})
	if err != nil || len(dealsPage.Items) != 1 {
		t.Fatalf("dealRepo.List failed after conversion: %v len=%d", err, len(dealsPage.Items))
	}
	if dl, err := dealRepo.Get(ctx, dealID); err != nil || dl == nil || dl.ID != dealsPage.Items[0].ID {
		t.Fatalf("dealRepo.Get failed after conversion: %v %+v", err, dl)
	}
	if _, _, _, err := repo.ConvertWithRelations(ctx, "one", "owner", "lead", LeadConversion{DealName: "Duplicate"}); err == nil {
		t.Fatal("duplicate conversion accepted")
	}
}
