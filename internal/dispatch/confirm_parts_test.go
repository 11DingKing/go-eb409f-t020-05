package dispatch

import (
	"testing"

	"microgrid-ops/internal/parts"
	"microgrid-ops/internal/workorder"
)

// TestConfirmPartsOnUnavailableRequisition covers the dual-signature contract
// for a requisition the warehouse cannot serve yet: the manager signature must
// be refused, the order must stay where it is, and no stock may leave the
// warehouse.
func TestConfirmPartsOnUnavailableRequisition(t *testing.T) {
	orch := newTestOrchestrator()
	registerCabin(orch, "C-50")
	if err := orch.Parts().RegisterPart(&parts.Part{SKU: "CELL-9", Name: "Battery Cell", Stock: 1, MinStock: 1}); err != nil {
		t.Fatalf("register part: %v", err)
	}

	wo, err := orch.CreateMaintenanceOrder("C-50", []string{"eng-1", "eng-2"}, workorder.PriorityNormal)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := orch.AuthorizeMaintenance(wo.ID, "chief-1"); err != nil {
		t.Fatalf("authorize: %v", err)
	}
	if _, err := orch.EnterCabin(wo.ID); err != nil {
		t.Fatalf("enter: %v", err)
	}
	wo, err = orch.RequestParts(wo.ID, "CELL-9", 5)
	if err != nil {
		t.Fatalf("request parts: %v", err)
	}
	if wo.State != workorder.StatePartsSuspended {
		t.Fatalf("state = %s, want parts_suspended", wo.State)
	}

	got, err := orch.ConfirmParts(wo.ID, "mgr-1")
	if err == nil {
		t.Fatalf("manager signature accepted for a requisition the warehouse cannot serve: order %+v", got)
	}

	after, err := orch.Orders().Get(wo.ID)
	if err != nil {
		t.Fatalf("get after refused confirmation: %v", err)
	}
	if after.State != workorder.StatePartsSuspended {
		t.Fatalf("state after refused confirmation = %s, want parts_suspended", after.State)
	}
	req, err := orch.Parts().GetRequisition(after.PartsRequisitionID)
	if err != nil {
		t.Fatalf("get requisition: %v", err)
	}
	if req.ManagerSigned || req.ManagerID != "" {
		t.Fatalf("manager signature recorded on an unserved requisition: %+v", req)
	}
	if req.Status != parts.RequisitionOutOfStock {
		t.Fatalf("requisition status = %s, want out_of_stock", req.Status)
	}
	p, err := orch.Parts().GetPart("CELL-9")
	if err != nil {
		t.Fatalf("get part: %v", err)
	}
	if p.Stock != 1 {
		t.Fatalf("stock = %d, want 1 (nothing may leave the warehouse)", p.Stock)
	}

	// Control: after emergency procurement the dual signature completes normally.
	if _, err := orch.EmergencyProcurement(wo.ID, "CELL-9", 10); err != nil {
		t.Fatalf("emergency procurement: %v", err)
	}
	confirmed, err := orch.ConfirmParts(wo.ID, "mgr-1")
	if err != nil {
		t.Fatalf("confirm after procurement: %v", err)
	}
	if confirmed.State != workorder.StatePartsConfirmed {
		t.Fatalf("state = %s, want parts_confirmed", confirmed.State)
	}
	req, _ = orch.Parts().GetRequisition(confirmed.PartsRequisitionID)
	if !req.IsDualSigned() {
		t.Fatalf("requisition should be dual-signed after a successful confirmation: %+v", req)
	}
}
