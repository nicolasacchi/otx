package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/tidwall/gjson"
)

// The requests of each command, as the OneTrust reference documents them. A
// request is "METHOD path?query", then " name: value" for each header to check,
// then " body". The body is compared as JSON; a query as a set. Paging
// parameters are left out. FILE is a JSON object, ARRAY a JSON array.
func TestDocumentedRequests(t *testing.T) {
	const inv, asm = "/api/inventory/v2/inventories", "/api/assessment/v2/assessments"
	const dsar, wp = "/api/datasubject/v2/requestqueues", "/api/audit-management/v1/audit-workpapers"
	const subject = "/rest/api/consent/v4/datasubjects/"
	const file, all = `{"k":"v"}`, `{"allTimeOption":"ESG.Metric.MetricData.AllTimeReportingPeriodOption"}`

	for _, c := range []struct {
		args string
		want []string
	}{
		{"auth token validate", []string{"GET /api/scim/v3/ResourceTypes"}},
		{"user schema list", []string{"GET /api/scim/v3/Schemas"}},
		{"user schema get urn:ietf:params:scim:schemas:core:2.0:User", []string{"GET /api/scim/v3/Schemas/urn:ietf:params:scim:schemas:core:2.0:User"}},
		{"user schema resource-types", []string{"GET /api/scim/v3/ResourceTypes"}},
		{"user group add-user g --user-ids a,b --yes", []string{`PATCH /api/scim/v2/Groups/g {"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],"Operations":[{"op":"add","path":"members","members":[{"value":"a","type":"User"},{"value":"b","type":"User"}]}]}`}},
		{"role list", []string{"GET /api/access/v3/roles"}},
		{"role assign r --user u --org o --yes", []string{`POST /api/access/v2/users/u/access-levels {"roleId":"r","organizationId":"o"}`}},
		{"role revoke r --user u --org o --yes", []string{`DELETE /api/access/v2/users/u/access-levels {"roleId":"r","organizationId":"o"}`}},
		{"org delete a --target b --yes", []string{"DELETE /api/access/v1/external/organizations/a?targetExternalId=b"}},
		{"auditlog activity search --user u", []string{"GET /api/audit/v1/users/u/activities"}},

		{"consent purpose list", []string{"GET /api/consentmanager/v2/purposes"}},
		{"consent purpose get p", []string{"GET /api/consentmanager/v2/purposes/p"}},
		{"consent collection-point list", []string{"GET /api/consentmanager/v1/collectionpoints"}},
		{"consent receipt get jane@example.com", []string{"POST /api/consent/v2/receipts identifier: jane@example.com {}"}},
		{"consent subject get jane@example.com", []string{"GET " + subject + "details identifier: jane@example.com"}},
		{"ucpm subject get jane@example.com", []string{"GET " + subject + "details identifier: jane@example.com"}},
		{"ucpm preference get jane@example.com", []string{"GET " + subject + "ds-profiles identifier: jane@example.com"}},
		{"ucpm subject create --data-subject-id jane@example.com --file FILE --yes", []string{"POST /api/consentmanager/v1/datasubjects/dataelements dataSubjectIdentifier: jane@example.com " + file}},
		{"ucpm preference update --preference-center c --data-subject-id jane@example.com --file FILE --yes", []string{"PUT /api/consentmanager/v1/preferencecenters/c/datasubjects/preferences identifier: jane@example.com " + file}},

		{"dsar request list --status NEW", []string{"GET " + dsar + "/en-us?status=NEW"}},
		{"dsar request list --language it", []string{"GET " + dsar + "/it"}},
		{"dsar request get r", []string{"GET " + dsar + "/r/language/en-us"}},
		{"dsar poll r", []string{"GET " + dsar + "/r/language/en-us"}},
		{"dsar request create --template t --file FILE --yes", []string{"POST " + dsar + "/t " + file}},
		{"dsar request cancel r --reason twice --yes", []string{"PUT " + dsar + `/r/movestages/en-us {"nextStage":"CANCELLED","comments":"twice"}`}},
		{"dsar request cancel r --stage REJECTED --yes", []string{"PUT " + dsar + `/r/movestages/en-us {"nextStage":"REJECTED"}`}},
		{"dsar stage update r --stage COMPLETE --yes", []string{"PUT " + dsar + `/r/movestages/en-us {"nextStage":"COMPLETE"}`}},
		{"dsar request custom-fields r --file FILE --yes", []string{"PUT " + dsar + "/r/customfields/en-us " + file}},
		{"dsar subtask list r", []string{"GET " + dsar + "/r/subtasks"}},
		{"dsar subtask complete r s --yes", []string{`PUT /api/datasubject/v2/subtasks/s/status {"status":"COMPLETED"}`}},

		{"assessment list --stage under_review,COMPLETED", []string{"GET " + asm + "?assessmentStatuses=UNDER_REVIEW&assessmentStatuses=COMPLETED"}},
		{"assessment get a", []string{"GET " + asm + "/a/export"}},
		{"assessment workflow complete a --result r --comment c --yes", []string{`POST /api/assessment/v1/assessments/a/review {"resultId":"r","closureComment":"c"}`}},
		{"assessment result list", []string{"GET " + asm + "/assessment-results"}},
		{"assessment link list v --reference-type inventory", []string{"GET " + asm + "/reference-objects/v/assessments?referenceType=INVENTORY"}},
		{"assessment link add a --to b,c --yes", []string{"POST " + asm + `/assessment-links {"fromId":"a","toIds":["b","c"]}`}},
		{"assessment risk list a", []string{"POST /api/risk/v2/risks/ASSESSMENT/a/risks {}"}},
		{"tprm vendor list", []string{"GET " + inv + "/vendors"}},
		{"tprm vendor get v", []string{"GET " + inv + "/vendors/v"}},
		{"tprm vendor create --file FILE --yes", []string{"POST " + inv + "/vendors " + file}},
		{"tprm vendor link-child p c --yes", []string{"POST " + inv + `/p/link-vendors ["c"]`}},
		{"tprm score get v", []string{"GET " + inv + "/vendors/v"}},
		{"tprm assessment list --vendor v", []string{"GET " + asm + "/reference-objects/v/assessments?referenceType=INVENTORY"}},
		{"tprm assessment list --stage COMPLETED", []string{"GET " + asm + "?assessmentStatuses=COMPLETED&templateTypes=VENDOR"}},
		{"tprm assessment get a", []string{"GET " + asm + "/a/export"}},
		{"tprm assessment complete a --yes", []string{"POST /api/assessment/v1/assessments/a/review {}"}},
		{"tprm questionnaire responses a", []string{"GET " + asm + "/a/export"}},

		{"datamap inventory list --type vendor", []string{"GET " + inv + "/vendors"}},
		{"datamap inventory get i --type processingactivity", []string{"GET " + inv + "/processing-activities/i"}},
		{"datamap inventory upsert-by-ref --type entity --file FILE --yes", []string{"PUT " + inv + "/entities/business-key " + file}},
		{"datamap link list i --type asset", []string{"GET " + inv + "/i/relations/assets"}},
		{"datamap link add i --type assets --file FILE --yes", []string{"POST " + inv + "/i/relations?entityType=assets [" + file + "]"}},
		{"datamap link add i --file ARRAY --yes", []string{"POST " + inv + "/i/relations [" + file + "]"}},
		{"datamap link remove i l --yes", []string{"DELETE " + inv + `/i/relations [{"inventoryAssociationId":"l"}]`}},
		{"datamap schema attributes-list --type vendor", []string{"GET /api/inventory/v2/schemas/vendors"}},
		{"datamap schema attribute-add --type vendor --file FILE --yes", []string{"POST /api/inventory/v2/schemas/vendors/attributes/ " + file}},

		{"discovery scan create --file FILE --yes", []string{"POST /api/discovery-scan-config/v2/scan-job " + file}},
		{"discovery scan list --data-source d", []string{"GET /api/discovery-scan-config/v2/scan-job/datasource/d"}},
		{"discovery scan status j", []string{"GET /api/discovery-scan-config/v2/scan-job/j"}},
		{"discovery poll j", []string{"GET /api/discovery-scan-config/v2/scan-job/j"}},
		{"discovery detector list", []string{"GET /api/label-manager/v2/custom-classifiers"}},
		{"discovery detector create --file FILE --yes", []string{"POST /api/label-manager/v2/custom-classifiers " + file}},
		{"risk it-risk list", []string{"POST /api/risk/v2/risks/pages {}"}},

		{"incident list", []string{"POST /api/incident/v1/incidents/search?sort=createdDate,desc {}"}},
		{"incident get i", []string{"GET /api/incident/v1/incidents/i"}},
		{"incident create --file FILE --yes", []string{"POST /api/incident/v1/incidents " + file}},
		{"incident update i --file FILE --yes", []string{"PUT /api/incident/v1/incidents/i " + file}},
		{"incident workflow-advance i --to Closed --yes", []string{`POST /api/incident/v1/assignments/entities/i/stage {"nextStageName":"Closed"}`}},

		{"audit workpaper list --file FILE", []string{"POST " + wp + "/pages " + file}},
		{"audit workpaper get w", []string{"GET " + wp + "/w/control-details", "GET " + wp + "/w/attribute-details"}},
		{"audit plan list", []string{"POST /api/audit-management/v1/audits/pages {}"}},
		{"audit plan get a", []string{"GET /api/audit-management/v1/audits/a"}},

		{"policy policy list", []string{"GET /api/enterprise-policy/v1/policies/list"}},
		{"policy policy get p --compliance-type standards", []string{"GET /api/enterprise-policy/v1/standards/p/details"}},
		{"policy policy create --file FILE --yes", []string{"POST /api/enterprise-policy/v1/policies/create " + file}},
		{"policy notice list", []string{"GET /api/privacynotice/v2/privacynotices"}},
		{"policy notice get n --date 2026-01-02T03:04:05", []string{"GET /api/privacynotice/v2/privacynotices/n?date=2026-01-02T03:04:05"}},

		{"workflow workflow export wf", []string{"GET /api/integrationmanager/v2/workflows/export?workflowName=wf"}},
		{"workflow task create --file FILE --yes", []string{"POST /api/task-management/v1/tasks " + file}},
		{"workflow task complete t --yes", []string{"GET /api/task-management/v1/tasks/t?taskTypeNameKey=Issue",
			`PUT /api/task-management/v1/tasks/t?taskTypeNameKey=Issue {"taskName":"n","status":"Closed","priority":"HIGH","isRequired":true,"collaborators":[{"collaboratorId":"u2","type":"USER"}]}`}},
		{"esg metric list", []string{"POST /api/esg-management/v1/metrics/metric-details " + all}},
		{"esg metric list --from 2026-01-01 --to 2026-03-31", []string{`POST /api/esg-management/v1/metrics/metric-details {"startDate":"2026-01-01","endDate":"2026-03-31"}`}},
	} {
		t.Run(c.args, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for name, content := range map[string]string{"FILE": file, "ARRAY": "[" + file + "]"} {
				if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got := 0
			_, _, err := runServer(t, func(w http.ResponseWriter, r *http.Request) {
				if got < len(c.want) {
					checkRequest(t, r, c.want[got])
				} else {
					t.Errorf("one request too many: %s %s", r.Method, r.URL)
				}
				got++
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"status":"COMPLETED","taskName":"n","isRequired":true,"priority":"HIGH","deadline":null,
					"taskAssignmentInformations":[{"assigneeId":"u1","isCollaborator":false},{"assigneeId":"u2","isCollaborator":true,"type":"USER"}]}`)
			}, strings.Fields(c.args)...)
			if err != nil {
				t.Errorf("err = %v", err)
			}
			if got != len(c.want) {
				t.Errorf("%d requests, want %d", got, len(c.want))
			}
		})
	}
}

func checkRequest(t *testing.T, r *http.Request, want string) {
	t.Helper()
	method, rest, _ := strings.Cut(want, " ")
	target, rest, _ := strings.Cut(rest, " ")
	path, rawQuery, _ := strings.Cut(target, "?")
	wantQuery, _ := url.ParseQuery(rawQuery)
	query := r.URL.Query()
	for _, paging := range []string{"page", "size", "startIndex", "count"} {
		query.Del(paging)
	}
	if r.Method != method || r.URL.Path != path || !reflect.DeepEqual(query, wantQuery) {
		t.Errorf("got  %s %s\nwant %s %s", r.Method, r.URL, method, target)
	}
	if name, value, ok := strings.Cut(rest, ": "); ok && !strings.HasPrefix(rest, "{") {
		value, rest, _ = strings.Cut(value, " ")
		if got := r.Header.Get(name); got != value {
			t.Errorf("header %s = %q, want %q", name, got, value)
		}
	}
	raw, _ := io.ReadAll(r.Body)
	var gotBody, wantBody any
	_ = json.Unmarshal(raw, &gotBody)
	_ = json.Unmarshal([]byte(rest), &wantBody)
	if !reflect.DeepEqual(gotBody, wantBody) {
		t.Errorf("body = %s, want %s", raw, rest)
	}
}

// What the API cannot do is an error before any request, not a wrong answer.
func TestRequestsThatOneTrustCannotServe(t *testing.T) {
	for _, args := range []string{
		"role assign r --org o --yes", "role assign r --user u --yes", "role revoke r assignment --user u --org o --yes",
		"org delete a --yes", "attach upload --file x --yes",
		"assessment list --approver u", "assessment list --respondent u", "assessment list --stage DRAFT",
		"assessment link list a", "assessment link list a --reference-type VENDOR", "assessment link add a --yes",
		"assessment attachment upload a --file x --yes", "tprm assessment list --vendor v --stage COMPLETED",
		"datamap inventory list", "datamap inventory list --type system", "datamap inventory upsert-by-ref ext --type vendor --yes",
		"dsar request create --file x --yes", "dsar stage update r --yes",
		"ucpm subject create --yes", "ucpm preference update --data-subject-id d --yes",
		"policy policy list --compliance-type other", "esg metric list --from 2026-Q1",
	} {
		_, _, err := runServer(t, func(_ http.ResponseWriter, r *http.Request) {
			t.Errorf("%s: sent %s %s", args, r.Method, r.URL)
		}, strings.Fields(args)...)
		if !isValidation(err) {
			t.Errorf("%s: err = %v, want a validation error", args, err)
		}
	}
}

func TestFiltersAppliedByOtx(t *testing.T) {
	for args, body := range map[string]string{
		"dsar request list --type access":  `[{"requestTypes":["Access","Delete"]},{"requestTypes":["Delete"]},{"requestTypes":null}]`,
		"incident list --stage closed":     `{"content":[{"incidentStageName":"Closed"},{"incidentStageName":"New"}],"totalPages":1}`,
		"assessment list --template t1,t2": `{"content":[{"templateId":"x","templateRootVersionId":"t2"},{"templateId":"y"}],"totalPages":1}`,
	} {
		stdout, _, err := runServer(t, func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/datasubject") && r.URL.Query().Get("page") != "0" {
				body = "[]"
			}
			_, _ = io.WriteString(w, body)
		}, strings.Fields(args)...)
		if err != nil || rowCount(t, stdout) != 1 {
			t.Errorf("%s: %s, err = %v", args, stdout, err)
		}
	}
}

func TestOrgGetReadsTheTree(t *testing.T) {
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/access/v1/external/organizations" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"organizationId":"1","name":"root","children":[{"organizationId":"2","children":null},{"organizationId":"3","externalId":"ext","name":"leaf"}]}`)
	}
	for _, id := range []string{"3", "ext"} {
		stdout, _, err := runServer(t, h, "org", "get", id)
		if err != nil || gjson.Get(stdout, "name").String() != "leaf" {
			t.Errorf("%s: %s, err = %v", id, stdout, err)
		}
	}
	_, _, err := runServer(t, h, "org", "get", "4")
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != "not_found" {
		t.Errorf("err = %v", err)
	}
}

func TestPreferencesFollowTheContinuationToken(t *testing.T) {
	var tokens []string
	stdout, _, err := runServer(t, func(w http.ResponseWriter, r *http.Request) {
		tokens = append(tokens, r.Header.Get("requestContinuation"))
		next := []string{`"t1"`, `"t2"`, `null`}[min(len(tokens)-1, 2)]
		_, _ = fmt.Fprintf(w, `{"content":[{"id":"%d"}],"requestContinuation":%s}`, len(tokens), next)
	}, "ucpm", "preference", "get", "jane@example.com")
	if err != nil || rowCount(t, stdout) != 3 || !reflect.DeepEqual(tokens, []string{"", "t1", "t2"}) {
		t.Errorf("tokens = %q, stdout = %s, err = %v", tokens, stdout, err)
	}
}

func TestScanListReadsEveryDataSource(t *testing.T) {
	h := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/discovery-scan-config/v3/system":
			writeRows(w, `"totalPages":1,"totalElements":2`, "content", 0, 2)
		default:
			writeRows(w, `"totalPages":1,"totalElements":3`, "content", 0, 3)
		}
	}
	for args, want := range map[string]int{"": 6, "--limit 4": 4, "--limit 3": 3} {
		stdout, stderr, err := runServer(t, h, append([]string{"discovery", "scan", "list"}, strings.Fields(args)...)...)
		if err != nil || rowCount(t, stdout) != want || strings.Contains(stderr, "more exist") != (want < 6) {
			t.Errorf("%q: %d rows, want %d; stderr = %q, err = %v", args, rowCount(t, stdout), want, stderr, err)
		}
	}
}

// uploads returns a server that keeps the requests and the parts of the uploads.
func uploads(t *testing.T, requests *[]string, parts map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Method+" "+r.URL.String())
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if params["boundary"] == "" {
			raw, _ := io.ReadAll(r.Body)
			parts["body"] = strings.TrimSpace(string(raw))
		} else {
			for mr := multipart.NewReader(r.Body, params["boundary"]); ; {
				p, err := mr.NextPart()
				if err != nil {
					break
				}
				raw, _ := io.ReadAll(p)
				parts[p.FormName()] = strings.TrimSpace(string(raw))
				parts[p.FormName()+" name"] = p.FileName()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"Id":"att"}`)
	}
}

func TestUploads(t *testing.T) {
	const documents = "POST /api/document/v2/attachments"
	const question = "/api/assessment/v2/assessments/a/sections/s/questions/q/attachments/manage"
	for args, want := range map[string]struct {
		requests []string
		parts    map[string]string
	}{
		"attach upload --file f.txt --ref r --type 50": {[]string{documents},
			map[string]string{"attachment": `{"FileName":"f.txt","RefIds":["r"],"Type":50}`, "file": "{}", "file name": "f.txt"}},
		"assessment attachment upload a --section s --question q --file f.txt": {[]string{documents, "POST " + question},
			map[string]string{"attachment": `{"FileName":"f.txt","RefIds":["a"],"Type":60}`,
				"body": `{"assessmentAttachmentCreateRequests":[{"attachmentId":"att","fileName":"f.txt"}]}`}},
		"workflow workflow import --file f.txt --name n": {[]string{"POST /api/integrationmanager/v2/workflows/import?name=n"},
			map[string]string{"file": "{}", "file name": "f.txt"}},
	} {
		t.Chdir(t.TempDir())
		if err := os.WriteFile("f.txt", []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		requests, parts := []string{}, map[string]string{}
		_, _, err := runServer(t, uploads(t, &requests, parts), append(strings.Fields(args), "--yes")...)
		if err != nil || !reflect.DeepEqual(requests, want.requests) {
			t.Errorf("%s: requests = %q, err = %v", args, requests, err)
		}
		for name, content := range want.parts {
			if parts[name] != content {
				t.Errorf("%s: %s = %q, want %q", args, name, parts[name], content)
			}
		}
	}
}

// A command without a documented endpoint says so in its help, and in its error
// when the tenant has no such route; other errors keep their meaning.
func TestUndocumentedEndpoints(t *testing.T) {
	if !strings.Contains(webhookListCmd.Long, "not in the public OneTrust API reference") {
		t.Errorf("help = %q", webhookListCmd.Long)
	}
	for _, c := range []struct {
		args, answer string
		status       int
		kind         string
		exit         int
	}{
		{"webhook list", `{"message":"No endpoint GET /x"}`, 404, "not_publicly_documented", 6},
		{"ethics case get c", `<html></html>`, 200, "not_publicly_documented", 6},
		{"ethics case get c", `{"message":"case c does not exist"}`, 404, "not_found", 4},
		{"webhook list", `{}`, 403, "forbidden_scope", 2},
		{"role list", `{"message":"No endpoint GET /x"}`, 404, "no_endpoint", 4},
		{"consent purpose get p", `{"message":"Purpose not found"}`, 404, "not_found", 4},
	} {
		_, _, err := runServer(t, func(w http.ResponseWriter, _ *http.Request) {
			if strings.HasPrefix(c.answer, "<") {
				w.Header().Set("Content-Type", "text/html")
			} else {
				w.Header().Set("Content-Type", "application/json")
			}
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.answer)
		}, strings.Fields(c.args)...)
		var apiErr *client.APIError
		if !errors.As(err, &apiErr) || apiErr.Kind != c.kind || apiErr.ExitCode() != c.exit {
			t.Errorf("%s with %d %s: err = %#v", c.args, c.status, c.answer, err)
			continue
		}
		noRoute := c.kind == "no_endpoint" || c.kind == "not_publicly_documented"
		if noRoute != strings.Contains(apiErr.Detail, "no API route") || noRoute && strings.Contains(strings.ToLower(apiErr.Hint), "verify the id") {
			t.Errorf("%s with %d: detail = %q, hint = %q", c.args, c.status, apiErr.Detail, apiErr.Hint)
		}
	}
}

// The scopes come with the token: no request after the token exchange.
func TestScopesComeFromTheToken(t *testing.T) {
	token := `{"access_token":"tok","expires_in":3600,"ot-scopes":"CONSENT_READ, DSAR"}`
	h := func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/oauth/token") {
			t.Errorf("sent %s %s", r.Method, r.URL)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, token)
	}
	run := func(args ...string) string {
		stdout, _, err := runServerAs(t, "", h, append(args, "--client-id", "i", "--client-secret", "s")...)
		if err != nil {
			t.Errorf("%q: %v", args, err)
		}
		return stdout
	}
	for _, group := range []string{"auth scopes", "role scope", "credential scope"} {
		if got := gjson.Get(run(append(strings.Fields(group), "list")...), "#.scope").Raw; strings.Join(strings.Fields(got), "") != `["CONSENT_READ","DSAR"]` {
			t.Errorf("%s list = %s", group, got)
		}
	}
	if got := gjson.Get(run("auth", "scopes", "check", "dsar"), "granted").Raw; got != "true" {
		t.Errorf("granted = %s", got)
	}
	if got := gjson.Get(run("auth", "scopes", "check", "OTHER"), "granted").Raw; got != "false" {
		t.Errorf("granted = %s", got)
	}
	token = `{"access_token":"tok","expires_in":3600}`
	if got := gjson.Get(run("auth", "scopes", "check", "OTHER"), "granted").String(); got != "unknown" {
		t.Errorf("granted = %s", got)
	}
	if got := gjson.Get(run("auth", "scopes", "list"), "available").Raw; got != "false" {
		t.Errorf("available = %s", got)
	}
}
