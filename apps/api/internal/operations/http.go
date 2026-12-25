package operations

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/OWEBCN/OSISWEB/apps/api/internal/authz"
)

// Handler exposes permission-gated Operational Core endpoints. Business writes
// remain default-deny until explicit actor/scope grants are approved.
type Handler struct {
	db            *sql.DB
	sessions      authz.SessionAuthenticator
	authorization *authz.Service
	originWrap func(http.Handler) http.Handler
}

func NewHandler(db *sql.DB, sessions authz.SessionAuthenticator, authorization *authz.Service, originWrap func(http.Handler) http.Handler) (*Handler, error) {
	if db == nil || sessions == nil || authorization == nil || originWrap == nil {
		return nil, errors.New("operational handler dependencies are required")
	}
	return &Handler{db: db, sessions: sessions, authorization: authorization, originWrap: originWrap}, nil
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/operations/periods/{periodID}/budgets", authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(http.HandlerFunc(h.listBudgetPlans)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/budget-scopes", authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(http.HandlerFunc(h.listBudgetScopes)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/budgets", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.manage", h.budgetPeriodScope)(http.HandlerFunc(h.createBudgetPlan))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/budgets/{planID}/revisions", authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(http.HandlerFunc(h.listBudgetRevisions)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/budgets/{planID}/revisions", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.manage", h.budgetPeriodScope)(http.HandlerFunc(h.createBudgetRevision))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/budget-revisions/{revisionID}/lines", authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(http.HandlerFunc(h.listBudgetLines)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/budget-revisions/{revisionID}/lines", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.manage", h.budgetPeriodScope)(http.HandlerFunc(h.createBudgetLine))))
	mux.Handle("PUT /api/v1/operations/periods/{periodID}/budget-revisions/{revisionID}/lines/{lineID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.manage", h.budgetPeriodScope)(http.HandlerFunc(h.updateBudgetLine))))
	mux.Handle("DELETE /api/v1/operations/periods/{periodID}/budget-revisions/{revisionID}/lines/{lineID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.manage", h.budgetPeriodScope)(http.HandlerFunc(h.deleteBudgetLine))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/budget-revisions/{revisionID}/history", authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(http.HandlerFunc(h.listBudgetEvents)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/budget-revisions/{revisionID}/submit", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.manage", h.budgetPeriodScope)(http.HandlerFunc(h.submitBudgetRevision))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/budget-revisions/{revisionID}/review", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.review", h.budgetPeriodScope)(http.HandlerFunc(h.reviewBudgetRevision))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/budget-revisions/{revisionID}/decision", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.decide", h.budgetPeriodScope)(http.HandlerFunc(h.decideBudgetRevision))))

	mux.Handle("GET /api/v1/operations/periods/{periodID}/fund-requests", authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.read", h.budgetPeriodScope)(http.HandlerFunc(h.listFundRequests)))
	mux.Handle("GET /api/v1/operations/finance/periods", http.HandlerFunc(h.listFinancePeriods))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/cashbook", authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.read", h.budgetPeriodScope)(http.HandlerFunc(h.listCashbookTransactions)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/cashbook/report", authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.read", h.budgetPeriodScope)(http.HandlerFunc(h.getCashbookReport)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/cashbook/report/export.xlsx", authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.read", h.budgetPeriodScope)(http.HandlerFunc(h.exportCashbookReportXLSX)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/budgets/actuals", authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.read", h.budgetPeriodScope)(http.HandlerFunc(h.getBudgetActualReport))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/budgets/actuals/export.xlsx", authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.read", h.budgetPeriodScope)(http.HandlerFunc(h.exportBudgetActualReportXLSX))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/finance-reports", authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(http.HandlerFunc(h.listFinanceReports)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/finance-reports", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.report.prepare", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.read", h.budgetPeriodScope)(http.HandlerFunc(h.prepareFinanceReport)))))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/finance-reports/{reportID}/versions", authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(http.HandlerFunc(h.listFinanceReportVersions)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/finance-reports/{reportID}/versions/{versionID}/export.xlsx", authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(http.HandlerFunc(h.exportFinanceReportVersionXLSX)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/finance-reports/{reportID}/versions/{versionID}/export.csv", authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(http.HandlerFunc(h.exportFinanceReportVersionCSV)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/finance-reports/{reportID}/history", authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(http.HandlerFunc(h.listFinanceReportEvents)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/finance-reports/{reportID}/versions", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.report.prepare", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.budget.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.read", h.budgetPeriodScope)(http.HandlerFunc(h.createFinanceReportVersion)))))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/finance-reports/versions/{versionID}/submit", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.report.prepare", h.budgetPeriodScope)(http.HandlerFunc(h.submitFinanceReport)))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/finance-reports/versions/{versionID}/review", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.report.review", h.budgetPeriodScope)(http.HandlerFunc(h.reviewFinanceReport)))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/finance-reports/versions/{versionID}/decision", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.report.read", h.budgetPeriodScope)(authz.RequirePermission(h.sessions, h.authorization, "finance.report.approve", h.budgetPeriodScope)(http.HandlerFunc(h.decideFinanceReport)))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/cashbook/income", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.post", h.budgetPeriodScope)(http.HandlerFunc(h.postCashbookIncome))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/cashbook/adjustments", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.adjust", h.budgetPeriodScope)(http.HandlerFunc(h.postCashbookAdjustment))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/cashbook/{transactionID}/reverse", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.adjust", h.budgetPeriodScope)(http.HandlerFunc(h.postCashbookReversal))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/cashbook/{transactionID}/history", authz.RequirePermission(h.sessions, h.authorization, "finance.cashbook.read", h.budgetPeriodScope)(http.HandlerFunc(h.listCashbookTransactionEvents)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.budgetPeriodScope)(http.HandlerFunc(h.createFundRequest))))
	mux.Handle("PUT /api/v1/operations/periods/{periodID}/fund-requests/{requestID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.budgetPeriodScope)(http.HandlerFunc(h.updateFundRequest))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/submit", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.budgetPeriodScope)(http.HandlerFunc(h.submitFundRequest))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/cancel", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.create", h.budgetPeriodScope)(http.HandlerFunc(h.cancelFundRequest))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/review", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.review", h.budgetPeriodScope)(http.HandlerFunc(h.reviewFundRequest))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/decision", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.decide", h.budgetPeriodScope)(http.HandlerFunc(h.decideFundRequest))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/verify", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.verify", h.budgetPeriodScope)(http.HandlerFunc(h.verifyFundRequest))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/disburse", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.disburse", h.budgetPeriodScope)(http.HandlerFunc(h.disburseFundRequest))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/fund-requests/{requestID}/history", authz.RequirePermission(h.sessions, h.authorization, "finance.fund_request.read", h.budgetPeriodScope)(http.HandlerFunc(h.listFundRequestEvents)))

	mux.Handle("POST /api/v1/operations/prokers", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.create", h.createProkerScope)(http.HandlerFunc(h.createProker))))
	mux.Handle("GET /api/v1/operations/divisions", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.activePeriodScope)(http.HandlerFunc(h.listDivisions)))
	mux.Handle("GET /api/v1/operations/prokers", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.activePeriodScope)(http.HandlerFunc(h.listProkers)))
	mux.Handle("GET /api/v1/operations/secretariat/overview", authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.read", h.activePeriodScope)(http.HandlerFunc(h.getSecretariatOverview)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/correspondence", authz.RequirePermission(h.sessions, h.authorization, "secretariat.correspondence.read", h.correspondencePeriodScope)(http.HandlerFunc(h.listCorrespondence)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/correspondence/{correspondenceID}/history", authz.RequirePermission(h.sessions, h.authorization, "secretariat.correspondence.read", h.correspondencePeriodScope)(http.HandlerFunc(h.listCorrespondenceHistory)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/correspondence", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "secretariat.correspondence.manage", h.correspondencePeriodScope)(http.HandlerFunc(h.createCorrespondence))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/documents", authz.RequirePermission(h.sessions, h.authorization, "secretariat.documents.read", h.correspondencePeriodScope)(http.HandlerFunc(h.listDocuments)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/documents", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "secretariat.documents.manage", h.correspondencePeriodScope)(http.HandlerFunc(h.createDocument))))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/documents/{documentID}/versions", authz.RequirePermission(h.sessions, h.authorization, "secretariat.documents.read", h.correspondencePeriodScope)(http.HandlerFunc(h.listDocumentVersions)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/documents/{documentID}/versions", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "secretariat.documents.manage", h.correspondencePeriodScope)(http.HandlerFunc(h.createDocumentVersion))))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.update", h.projectScope)(http.HandlerFunc(h.updateProker))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/submit", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.submit", h.projectScope)(http.HandlerFunc(h.submitProker))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/administrative-review", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.admin_review", h.projectScope)(http.HandlerFunc(h.reviewProker))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/decision", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.approve", h.projectScope)(http.HandlerFunc(h.decideProker))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/request-changes", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.admin_review", h.projectScope)(http.HandlerFunc(h.requestChangesProker))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/reject", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.approve", h.projectScope)(http.HandlerFunc(h.rejectProker))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/cancel", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.cancel", h.projectScope)(http.HandlerFunc(h.cancelProker))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.projectScope)(http.HandlerFunc(h.getProker)))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/history", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.projectScope)(http.HandlerFunc(h.getProkerHistory)))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/checklist", authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.read", h.projectScope)(http.HandlerFunc(h.listProkerChecklist)))
	mux.Handle("GET /api/v1/operations/periods/{periodID}/checklist-templates", authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.read", h.checklistTemplatePeriodScope)(http.HandlerFunc(h.listChecklistTemplates)))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/checklist-templates", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.manage", h.checklistTemplatePeriodScope)(http.HandlerFunc(h.createChecklistTemplate))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/checklist-templates/{templateID}/items", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.manage", h.checklistTemplatePeriodScope)(http.HandlerFunc(h.addChecklistTemplateItem))))
	mux.Handle("PUT /api/v1/operations/periods/{periodID}/checklist-templates/{templateID}/items/{itemID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.manage", h.checklistTemplatePeriodScope)(http.HandlerFunc(h.updateChecklistTemplateItem))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/checklist-templates/{templateID}/publish", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.manage", h.checklistTemplatePeriodScope)(http.HandlerFunc(h.publishChecklistTemplate))))
	mux.Handle("POST /api/v1/operations/periods/{periodID}/checklist-templates/{templateID}/versions", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.manage", h.checklistTemplatePeriodScope)(http.HandlerFunc(h.createChecklistTemplateVersion))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/checklist", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.manage", h.projectScope)(http.HandlerFunc(h.createProkerChecklistItem))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/checklist/apply-template", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.manage", h.projectScope)(http.HandlerFunc(h.applyProkerChecklistTemplate))))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/checklist/{itemID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.manage", h.projectScope)(http.HandlerFunc(h.updateProkerChecklistItem))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/checklist/{itemID}/history", authz.RequirePermission(h.sessions, h.authorization, "proker.checklist.read", h.projectScope)(http.HandlerFunc(h.getProkerChecklistHistory)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/amendments", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.amend", h.projectScope)(http.HandlerFunc(h.createProkerAmendment))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/amendments", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.projectScope)(http.HandlerFunc(h.listProkerAmendments)))



	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/activities", authz.RequirePermission(h.sessions, h.authorization, "activity.read", h.projectScope)(http.HandlerFunc(h.listProkerActivities)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/activities", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "activity.manage", h.projectScope)(http.HandlerFunc(h.createProkerActivity))))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/activities/{activityID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "activity.manage", h.projectScope)(http.HandlerFunc(h.updateProkerActivity))))

	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/activities/{activityID}/rundown", authz.RequirePermission(h.sessions, h.authorization, "activity.read", h.projectScope)(http.HandlerFunc(h.listActivityRundown)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/activities/{activityID}/rundown", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "activity.manage", h.projectScope)(http.HandlerFunc(h.createActivityRundown))))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/activities/{activityID}/rundown/{rundownID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "activity.manage", h.projectScope)(http.HandlerFunc(h.updateActivityRundown))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/activities/{activityID}/needs", authz.RequirePermission(h.sessions, h.authorization, "activity.read", h.projectScope)(http.HandlerFunc(h.listActivityNeeds)))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/activities/{activityID}/needs/{needID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "activity.manage", h.projectScope)(http.HandlerFunc(h.updateActivityNeed))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/activities/{activityID}/needs", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "activity.manage", h.projectScope)(http.HandlerFunc(h.createActivityNeed))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/milestones", authz.RequirePermission(h.sessions, h.authorization, "milestone.read", h.projectScope)(http.HandlerFunc(h.listProkerMilestones)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/milestones", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "milestone.manage", h.projectScope)(http.HandlerFunc(h.createProkerMilestone))))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/milestones/{milestoneID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "milestone.manage", h.projectScope)(http.HandlerFunc(h.updateProkerMilestone))))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/milestones/reorder", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "milestone.manage", h.projectScope)(http.HandlerFunc(h.reorderProkerMilestones))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/milestones/{milestoneID}/dependencies/{dependsOnID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "milestone.manage", h.projectScope)(http.HandlerFunc(h.addMilestoneDependency))))
	mux.Handle("DELETE /api/v1/operations/prokers/{prokerID}/milestones/{milestoneID}/dependencies/{dependsOnID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "milestone.manage", h.projectScope)(http.HandlerFunc(h.removeMilestoneDependency))))


	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/issues", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.projectScope)(http.HandlerFunc(h.listProkerIssues)))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/eligible-members/issues", authz.RequirePermission(h.sessions, h.authorization, "issue.manage", h.projectScope)(http.HandlerFunc(h.listProkerIssueEligibleMembers)))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/eligible-members/tasks", authz.RequirePermission(h.sessions, h.authorization, "task.manage", h.projectScope)(http.HandlerFunc(h.listProkerEligibleMembers)))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/eligible-members/activities", authz.RequirePermission(h.sessions, h.authorization, "activity.manage", h.projectScope)(http.HandlerFunc(h.listProkerEligibleMembers)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/issues", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "issue.manage", h.projectScope)(http.HandlerFunc(h.createProkerIssue))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/issues/{issueID}/history", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.projectScope)(http.HandlerFunc(h.getProkerIssueHistory)))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/issues/{issueID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "issue.manage", h.projectScope)(http.HandlerFunc(h.updateProkerIssue))))

	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/eligible-members/roles", authz.RequirePermission(h.sessions, h.authorization, "proker.manage_roles", h.projectScope)(http.HandlerFunc(h.listProkerEligibleMembers)))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/eligible-members/committee", authz.RequirePermission(h.sessions, h.authorization, "committee.manage", h.projectScope)(http.HandlerFunc(h.listProkerEligibleMembers)))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/roles", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.projectScope)(http.HandlerFunc(h.listProkerRoles)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/roles", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.manage_roles", h.projectScope)(http.HandlerFunc(h.assignProkerRole))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/roles/{roleID}/end", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.manage_roles", h.projectScope)(http.HandlerFunc(h.endProkerRole))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/committee", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.projectScope)(http.HandlerFunc(h.listProkerCommittee)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/committee/sections", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "committee.manage", h.projectScope)(http.HandlerFunc(h.createProkerCommitteeSection))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/committee/members", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "committee.manage", h.projectScope)(http.HandlerFunc(h.assignProkerCommitteeMember))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/committee/members/{committeeMemberID}/end", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "committee.manage", h.projectScope)(http.HandlerFunc(h.endProkerCommitteeMember))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/tasks", authz.RequirePermission(h.sessions, h.authorization, "task.read", h.projectScope)(http.HandlerFunc(h.listProkerTasks)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/tasks", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "task.manage", h.projectScope)(http.HandlerFunc(h.createProkerTask))))
	mux.Handle("PUT /api/v1/operations/prokers/{prokerID}/tasks/{taskID}", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "task.manage", h.projectScope)(http.HandlerFunc(h.updateProkerTask))))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/tasks/{taskID}/history", authz.RequirePermission(h.sessions, h.authorization, "task.read", h.projectScope)(http.HandlerFunc(h.getProkerTaskHistory)))
	mux.Handle("GET /api/v1/operations/prokers/{prokerID}/amendments/{amendmentID}", authz.RequirePermission(h.sessions, h.authorization, "proker.read", h.projectScope)(http.HandlerFunc(h.getProkerAmendment)))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/amendments/{amendmentID}/administrative-review", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.admin_review", h.projectScope)(http.HandlerFunc(h.reviewProkerAmendment))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/amendments/{amendmentID}/request-changes", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.admin_review", h.projectScope)(http.HandlerFunc(h.requestProkerAmendmentChanges))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/amendments/{amendmentID}/approve", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.approve", h.projectScope)(http.HandlerFunc(h.approveProkerAmendment))))
	mux.Handle("POST /api/v1/operations/prokers/{prokerID}/amendments/{amendmentID}/reject", h.originWrap(authz.RequirePermission(h.sessions, h.authorization, "proker.approve", h.projectScope)(http.HandlerFunc(h.rejectProkerAmendment))))
}

type prokerSummary struct {
	ID              string  `json:"id"`
	PeriodID        string  `json:"period_id"`
	DivisionID      *string `json:"division_id"`
	Code            string  `json:"code"`
	Title           string  `json:"title"`
	Purpose         string  `json:"purpose"`
	Description     string  `json:"description"`
	StartsOn        *string `json:"starts_on"`
	EndsOn          *string `json:"ends_on"`
	Status          string  `json:"status"`
	WorkflowStatus  string  `json:"workflow_status"`
	ProgressPercent int     `json:"progress_percent"`
	Outcome         string  `json:"outcome"`
	UpdatedAt       string  `json:"updated_at"`
}

func (h *Handler) activePeriodScope(r *http.Request) (authz.Scope, error) {
	var periodID string
	err := h.db.QueryRowContext(r.Context(), "SELECT id::text FROM organization.periods WHERE status='active'").Scan(&periodID)
	if err != nil {
		return authz.Scope{}, err
	}
	return authz.Scope{Type: authz.ScopePeriod, PeriodID: periodID}, nil
}

func (h *Handler) createProkerScope(r *http.Request) (authz.Scope, error) {
	divisionID := strings.TrimSpace(r.URL.Query().Get("division_id"))
	if divisionID == "" {
		return h.activePeriodScope(r)
	}
	if !validOperationsUUID(divisionID) {
		return authz.Scope{}, errors.New("invalid division id")
	}
	var periodID string
	err := h.db.QueryRowContext(r.Context(), `
		SELECT p.id::text
		FROM organization.periods p
		INNER JOIN organization.divisions d ON d.period_id = p.id
		WHERE p.status = 'active' AND d.status = 'active' AND d.id = $1::uuid
	`, divisionID).Scan(&periodID)
	if err != nil {
		return authz.Scope{}, err
	}
	return authz.Scope{Type: authz.ScopeDivision, PeriodID: periodID, DivisionID: divisionID}, nil
}

func (h *Handler) projectScope(r *http.Request) (authz.Scope, error) {
	projectID := strings.TrimSpace(r.PathValue("prokerID"))
	if !validOperationsUUID(projectID) {
		return authz.Scope{}, errors.New("invalid Proker id")
	}
	return authz.Scope{Type: authz.ScopeProject, ProjectID: projectID}, nil
}

type divisionOption struct {
	ID string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

func (h *Handler) listDivisions(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text, division_code, name
		FROM organization.divisions
		WHERE period_id=$1::uuid AND status='active'
		ORDER BY sort_order, name
	`, scope.PeriodID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]divisionOption, 0)
	for rows.Next() {
		var item divisionOption
		if err := rows.Scan(&item.ID, &item.Code, &item.Name); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) listProkers(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopePeriod || !validOperationsUUID(scope.PeriodID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT id::text, period_id::text, division_id::text, code, title, purpose, description,
		       starts_on::text, ends_on::text, status, workflow_status, progress_percent, outcome, to_char(updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.prokers
		WHERE period_id=$1::uuid
		ORDER BY created_at DESC, code ASC
	`, scope.PeriodID)
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	defer rows.Close()
	items := make([]prokerSummary, 0)
	for rows.Next() {
		var item prokerSummary
		var divisionID, startsOn, endsOn sql.NullString
		if err := rows.Scan(&item.ID, &item.PeriodID, &divisionID, &item.Code, &item.Title, &item.Purpose, &item.Description, &startsOn, &endsOn, &item.Status, &item.WorkflowStatus, &item.ProgressPercent, &item.Outcome, &item.UpdatedAt); err != nil {
			writeOperationsError(w, http.StatusServiceUnavailable)
			return
		}
		if divisionID.Valid {
			item.DivisionID = &divisionID.String
		}
		if startsOn.Valid {
			item.StartsOn = &startsOn.String
		}
		if endsOn.Valid {
			item.EndsOn = &endsOn.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	writeOperationsJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getProker(w http.ResponseWriter, r *http.Request) {
	scope, ok := authz.ScopeFromContext(r.Context())
	if !ok || scope.Type != authz.ScopeProject || !validOperationsUUID(scope.ProjectID) {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	var item prokerSummary
	var divisionID, startsOn, endsOn sql.NullString
	err := h.db.QueryRowContext(r.Context(), `
		SELECT id::text, period_id::text, division_id::text, code, title, purpose, description,
		       starts_on::text, ends_on::text, status, workflow_status, progress_percent, outcome, to_char(updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
		FROM operations.prokers WHERE id=$1::uuid
	`, scope.ProjectID).Scan(&item.ID, &item.PeriodID, &divisionID, &item.Code, &item.Title, &item.Purpose, &item.Description, &startsOn, &endsOn, &item.Status, &item.WorkflowStatus, &item.ProgressPercent, &item.Outcome, &item.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeOperationsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		writeOperationsError(w, http.StatusServiceUnavailable)
		return
	}
	if divisionID.Valid {
		item.DivisionID = &divisionID.String
	}
	if startsOn.Valid {
		item.StartsOn = &startsOn.String
	}
	if endsOn.Valid {
		item.EndsOn = &endsOn.String
	}
	writeOperationsJSON(w, http.StatusOK, item)
}

func writeOperationsError(w http.ResponseWriter, status int) {
	writeOperationsJSON(w, status, map[string]string{"error": "request could not be completed"})
}

func writeOperationsJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
