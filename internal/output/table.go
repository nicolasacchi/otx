package output

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/jedib0t/go-pretty/v6/table"
	"golang.org/x/term"
)

type FormatFunc func(any) string

type ColumnDef struct {
	Header string
	Key    string // a key, or a path into objects and arrays: "versions.0.label"
	Format FormatFunc
}

// commandColumns maps "<group>.<verb>" to column definitions for table output.
// Commands without an entry fall back to JSON.
var commandColumns = map[string][]ColumnDef{
	"config.list": {
		{Header: "NAME", Key: "name"},
		{Header: "CLIENT ID", Key: "client_id"},
		{Header: "WRITE", Key: "write"},
		{Header: "BASE URL", Key: "base_url"},
		{Header: "DEFAULT", Key: "default"},
	},
	"auth.scopes.list": {
		{Header: "SCOPE", Key: "scope"},
	},

	// --- consent ---
	"consent.receipt.list": {
		{Header: "ID", Key: "id"},
		{Header: "DATA SUBJECT", Key: "dataSubjectIdentifier", Format: Truncate80},
		{Header: "COLLECTION POINT", Key: "collectionPointName", Format: Truncate80},
		{Header: "CREATED", Key: "consentCreationDate"},
	},
	"consent.purpose.list": {
		{Header: "ID", Key: "purposeId"},
		{Header: "NAME", Key: "versions.0.label", Format: Truncate80},
		{Header: "STATUS", Key: "versions.0.status"},
		{Header: "VERSION", Key: "versions.0.version"},
		{Header: "PUBLISHED", Key: "publishedDate"},
	},
	"consent.group.list": {
		{Header: "ID", Key: "consentGroupId"},
		{Header: "NAME", Key: "name"},
		{Header: "EXTERNAL NAME", Key: "externalName"},
	},
	"consent.collection-point.list": {
		{Header: "ID", Key: "Id"},
		{Header: "NAME", Key: "Name", Format: Truncate80},
		{Header: "TYPE", Key: "CollectionPointType"},
		{Header: "STATUS", Key: "Status"},
	},
	"consent.subject.list": {
		{Header: "ID", Key: "id"},
		{Header: "IDENTIFIER", Key: "identifier", Format: Truncate80},
		{Header: "CREATED", Key: "createdDate"},
	},

	// --- ucpm ---
	"ucpm.subject.list": {
		{Header: "ID", Key: "id"},
		{Header: "IDENTIFIER", Key: "identifier", Format: Truncate80},
		{Header: "CREATED", Key: "createdDate"},
	},

	// --- auth.token ---
	"auth.token.get": {
		{Header: "FIELD", Key: "field"},
		{Header: "VALUE", Key: "value"},
	},

	// --- dsar ---
	"dsar.request.list": {
		{Header: "ID", Key: "requestQueueRefId"},
		{Header: "STAGE", Key: "status"},
		{Header: "TYPES", Key: "requestTypes", Format: Truncate80},
		{Header: "SUBJECT", Key: "email", Format: Truncate80},
		{Header: "CREATED", Key: "dateCreated"},
	},
	"dsar.subtask.list": {
		{Header: "ID", Key: "subTaskId"},
		{Header: "NAME", Key: "subTaskName", Format: Truncate80},
		{Header: "STATUS", Key: "subTaskStatus"},
	},

	// --- assessment ---
	"assessment.list": {
		{Header: "ID", Key: "assessmentId"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "STAGE", Key: "status"},
		{Header: "TEMPLATE", Key: "templateName", Format: Truncate80},
		{Header: "CREATED", Key: "createDt"},
	},

	// --- workflow ---
	"workflow.workflow.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name"},
		{Header: "STATUS", Key: "status"},
	},
	"workflow.task.list": {
		{Header: "ID", Key: "id"},
		{Header: "TITLE", Key: "title", Format: Truncate80},
		{Header: "STATUS", Key: "status"},
		{Header: "ASSIGNEE", Key: "assigneeId"},
	},
	"workflow.approval.list": {
		{Header: "ID", Key: "id"},
		{Header: "SUBJECT", Key: "subject", Format: Truncate80},
		{Header: "STATUS", Key: "status"},
	},

	// --- user / scim ---
	"user.list": {
		{Header: "ID", Key: "id"},
		{Header: "USERNAME", Key: "userName"},
		{Header: "DISPLAY", Key: "displayName"},
		{Header: "ACTIVE", Key: "active"},
	},
	"user.group.list": {
		{Header: "ID", Key: "id"},
		{Header: "DISPLAY", Key: "displayName"},
		{Header: "MEMBERS", Key: "members"},
	},

	// --- role / credential / org ---
	"role.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name"},
		{Header: "SOURCE", Key: "source"},
		{Header: "DESCRIPTION", Key: "description", Format: Truncate80},
	},
	"credential.client.list": {
		{Header: "CLIENT ID", Key: "clientId"},
		{Header: "NAME", Key: "name"},
		{Header: "CREATED", Key: "createdDate"},
	},
	"credential.api-key.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name"},
		{Header: "CREATED", Key: "createdDate"},
	},
	"org.list": {
		{Header: "ID", Key: "organizationId"},
		{Header: "EXTERNAL ID", Key: "externalId"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "PARENT", Key: "parentOrganizationId"},
	},

	// --- webhook ---
	"webhook.list": {
		{Header: "ID", Key: "id"},
		{Header: "URL", Key: "url", Format: Truncate80},
		{Header: "EVENTS", Key: "events"},
		{Header: "ACTIVE", Key: "active"},
	},
	"webhook.event.list": {
		{Header: "ID", Key: "id"},
		{Header: "EVENT", Key: "eventType"},
		{Header: "STATUS", Key: "status"},
		{Header: "CREATED", Key: "createdDate"},
	},

	// --- export ---
	"export.bulk.list": {
		{Header: "ID", Key: "runId"},
		{Header: "TYPE", Key: "exportType"},
		{Header: "STATUS", Key: "status"},
		{Header: "CREATED", Key: "createdDate"},
	},

	// --- tprm ---
	"tprm.vendor.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "STATUS", Key: "status.key"},
		{Header: "RISK", Key: "riskLevel"},
	},

	// --- datamap ---
	"datamap.inventory.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "ORGANIZATION", Key: "organization.value", Format: Truncate80},
		{Header: "STATUS", Key: "status.key"},
	},
	"datamap.classification.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "SOURCE", Key: "source"},
	},

	// --- discovery ---
	"discovery.scan.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "DATA SOURCE", Key: "sourceSystemId"},
		{Header: "STATUS", Key: "status"},
		{Header: "CREATED", Key: "createdDate"},
	},
	"discovery.detector.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "TYPE", Key: "detectorType"},
	},

	// --- risk ---
	"risk.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "OWNER", Key: "ownerId"},
		{Header: "SCORE", Key: "score"},
		{Header: "STAGE", Key: "stage"},
	},

	// --- audit/incident/policy (P4) ---
	"audit.workpaper.list": {
		{Header: "ID", Key: "workpaperId"},
		{Header: "NUMBER", Key: "number"},
		{Header: "CONTROL", Key: "entityDetail.name", Format: Truncate80},
		{Header: "STAGE", Key: "stage.name"},
		{Header: "AUDIT", Key: "auditName", Format: Truncate80},
	},
	"audit.finding.list": {
		{Header: "ID", Key: "id"},
		{Header: "TITLE", Key: "title", Format: Truncate80},
		{Header: "SEVERITY", Key: "severity"},
		{Header: "STATUS", Key: "status"},
	},
	"incident.list": {
		{Header: "ID", Key: "incidentId"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "TYPE", Key: "incidentTypeName"},
		{Header: "STAGE", Key: "incidentStageName"},
		{Header: "CREATED", Key: "createdDate"},
	},
	"policy.policy.list": {
		{Header: "ID", Key: "guid"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "ORGANIZATION", Key: "organizationName", Format: Truncate80},
		{Header: "EFFECTIVE", Key: "effectiveDate"},
	},
	"policy.notice.list": {
		{Header: "ID", Key: "id"},
		{Header: "VERSIONS", Key: "numberOfVersions"},
		{Header: "LAST PUBLISHED", Key: "lastPublishedDate"},
		{Header: "CREATED", Key: "createdDate"},
	},
	"policy.template.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "FRAMEWORK", Key: "framework"},
	},

	// --- esg / ethics / coi (P5) ---
	"esg.metric.list": {
		{Header: "ID", Key: "metricId"},
		{Header: "NAME", Key: "metricName", Format: Truncate80},
		{Header: "FRAMEWORK", Key: "frameworkName"},
		{Header: "VALUE", Key: "aggregatedTotalValue"},
		{Header: "UNIT", Key: "uom"},
	},
	"esg.framework.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name"},
	},
	"ethics.case.list": {
		{Header: "ID", Key: "id"},
		{Header: "SUBJECT", Key: "subject", Format: Truncate80},
		{Header: "STATUS", Key: "status"},
		{Header: "CREATED", Key: "createdDate"},
	},
	"coi.disclosure.list": {
		{Header: "ID", Key: "id"},
		{Header: "TYPE", Key: "type"},
		{Header: "STATUS", Key: "status"},
		{Header: "CREATED", Key: "createdDate"},
	},

	"ucpm.preference.get": {
		{Header: "PURPOSE ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "STATUS", Key: "status"},
		{Header: "LAST TRANSACTION", Key: "lastTransactionDate"},
	},

	"assessment.link.list": {
		{Header: "ID", Key: "assessmentId"},
		{Header: "NUMBER", Key: "assessmentNumber"},
		{Header: "NAME", Key: "assessmentName", Format: Truncate80},
		{Header: "LINK", Key: "linkType"},
	},

	"assessment.result.list": {
		{Header: "ID", Key: "id"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "TEMPLATE TYPE", Key: "templateType"},
		{Header: "ACTIVE", Key: "active"},
	},

	"datamap.link.list": {
		{Header: "LINK ID", Key: "inventoryAssociationId"},
		{Header: "INVENTORY ID", Key: "inventoryId"},
	},

	"audit.plan.list": {
		{Header: "ID", Key: "auditId"},
		{Header: "NUMBER", Key: "number"},
		{Header: "NAME", Key: "name", Format: Truncate80},
		{Header: "STAGE", Key: "stage.name"},
		{Header: "START", Key: "startDate"},
		{Header: "END", Key: "endDate"},
	},

	// --- auditlog ---
	"auditlog.login-history": {
		{Header: "USER", Key: "userId"},
		{Header: "IP", Key: "ipAddress"},
		{Header: "STATUS", Key: "status"},
		{Header: "TIMESTAMP", Key: "createDT"},
	},
	"auditlog.activity.search": {
		{Header: "EVENT", Key: "event"},
		{Header: "FIELD", Key: "fieldName"},
		{Header: "OLD", Key: "oldValue", Format: Truncate80},
		{Header: "NEW", Key: "newValue", Format: Truncate80},
		{Header: "BY", Key: "updatedBy"},
		{Header: "DATE", Key: "date"},
	},
}

// PrintTable renders data using the column definition registered for command.
// Returns an error if no definition exists or the JSON shape is unusable.
func PrintTable(command string, data json.RawMessage) error {
	columns, ok := commandColumns[command]
	if !ok {
		return fmt.Errorf("no table definition for %s", command)
	}

	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		var single map[string]any
		if err2 := json.Unmarshal(data, &single); err2 != nil {
			return fmt.Errorf("cannot render %s as table: %w", command, err)
		}
		rows = []map[string]any{single}
	}

	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	if term.IsTerminal(int(os.Stdout.Fd())) {
		t.SetStyle(table.StyleLight)
	} else {
		t.SetStyle(table.StyleDefault)
	}

	header := make(table.Row, len(columns))
	for i, col := range columns {
		header[i] = col.Header
	}
	t.AppendHeader(header)

	for _, row := range rows {
		r := make(table.Row, len(columns))
		for i, col := range columns {
			val := lookup(row, col.Key)
			if col.Format != nil {
				r[i] = col.Format(val)
			} else {
				r[i] = formatValue(val)
			}
		}
		t.AppendRow(r)
	}

	t.Render()
	return nil
}

// lookup reads a column key from a row; nil when the path does not exist.
func lookup(row any, path string) any {
	for _, key := range strings.Split(path, ".") {
		switch v := row.(type) {
		case map[string]any:
			row = v[key]
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(v) {
				return nil
			}
			row = v[i]
		default:
			return nil
		}
	}
	return row
}

func formatValue(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return val
	case float64:
		if val == float64(int64(val)) {
			return fmt.Sprintf("%d", int64(val))
		}
		return fmt.Sprintf("%.2f", val)
	case bool:
		if val {
			return "true"
		}
		return "false"
	case []any:
		parts := make([]string, len(val))
		for i, item := range val {
			parts[i] = fmt.Sprintf("%v", item)
		}
		return strings.Join(parts, ", ")
	default:
		b, _ := json.Marshal(val)
		return string(b)
	}
}

// Truncate80 trims long values to 80 chars + ellipsis for table rendering.
func Truncate80(v any) string {
	s := formatValue(v)
	if len(s) > 80 {
		return s[:77] + "..."
	}
	return s
}
