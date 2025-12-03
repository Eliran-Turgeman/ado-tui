package azdo

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"azdo-tui/internal/config"
)

const apiVersion = "7.0"

// Client wraps calls to the Azure DevOps REST API.
type Client struct {
	organizationURL string
	project         string
	pat             string
	httpClient      *http.Client
}

// NewClient builds a Client from configuration.
func NewClient(cfg config.Config) *Client {
	return &Client{
		organizationURL: strings.TrimSuffix(cfg.OrganizationURL, "/"),
		project:         cfg.Project,
		pat:             cfg.PAT,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

// ListWorkItemsByWiql executes a WIQL query and returns the resolved work items.
func (c *Client) ListWorkItemsByWiql(query string) ([]WorkItem, error) {
	payload := map[string]string{"query": query}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(payload); err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/%s/_apis/wit/wiql?api-version=%s", c.organizationURL, url.PathEscape(c.project), apiVersion)
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	var wiqlResp struct {
		WorkItems []WorkItemRef `json:"workItems"`
	}

	if err := c.doRequest(req, &wiqlResp); err != nil {
		return nil, err
	}

	if len(wiqlResp.WorkItems) == 0 {
		return []WorkItem{}, nil
	}

	ids := make([]int, 0, len(wiqlResp.WorkItems))
	for _, ref := range wiqlResp.WorkItems {
		ids = append(ids, ref.ID)
	}

	return c.getWorkItemsBatch(ids)
}

// GetWorkItem fetches a single work item by ID.
func (c *Client) GetWorkItem(id int) (WorkItem, error) {
	url := fmt.Sprintf("%s/_apis/wit/workitems/%d?$expand=relations&api-version=%s", c.projectBaseURL(), id, apiVersion)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return WorkItem{}, err
	}

	var wi WorkItem
	if err := c.doRequest(req, &wi); err != nil {
		return WorkItem{}, err
	}
	return wi, nil
}

// UpdateWorkItemFields updates fields on a work item.
func (c *Client) UpdateWorkItemFields(id int, fields map[string]interface{}) (WorkItem, error) {
	ops := buildFieldPatch(fields)
	return c.patchWorkItem(id, ops)
}

// CreateWorkItem creates a new work item of the given type.
func (c *Client) CreateWorkItem(workItemType string, fields map[string]interface{}) (WorkItem, error) {
	ops := buildFieldPatch(fields)
	url := fmt.Sprintf("%s/_apis/wit/workitems/$%s?api-version=%s", c.projectBaseURL(), url.PathEscape(workItemType), apiVersion)
	return c.submitPatchRequest(url, ops)
}

// LinkWorkItems creates a relation between source and target IDs using the provided link type.
func (c *Client) LinkWorkItems(sourceID, targetID int, linkType string) (WorkItem, error) {
	targetURL := fmt.Sprintf("%s/_apis/wit/workItems/%d", c.organizationURL, targetID)
	ops := []patchOperation{{
		Op:   "add",
		Path: "/relations/-",
		Value: map[string]interface{}{
			"rel": linkType,
			"url": targetURL,
		},
	}}
	return c.patchWorkItem(sourceID, ops)
}

// MoveWorkItemToIteration updates the iteration path for a work item.
func (c *Client) MoveWorkItemToIteration(id int, iterationPath string) (WorkItem, error) {
	return c.UpdateWorkItemFields(id, map[string]interface{}{
		"System.IterationPath": iterationPath,
	})
}

// ListIterations fetches the classification node tree for iterations and flattens it.
func (c *Client) ListIterations() ([]Iteration, error) {
	url := fmt.Sprintf("%s/_apis/wit/classificationnodes/iterations?$depth=5&api-version=%s", c.projectBaseURL(), apiVersion)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	var root iterationNode
	if err := c.doRequest(req, &root); err != nil {
		return nil, err
	}

	var items []Iteration
	flattenIterationNode(root, &items)
	return items, nil
}

// getWorkItemsBatch resolves multiple work items in a single request.
func (c *Client) getWorkItemsBatch(ids []int) ([]WorkItem, error) {
	if len(ids) == 0 {
		return []WorkItem{}, nil
	}

	payload := workItemBatchRequest{
		IDs: ids,
		Fields: []string{
			"System.Id",
			"System.Title",
			"System.State",
			"System.WorkItemType",
			"System.AssignedTo",
			"System.IterationPath",
			"System.Description",
		},
		Expand: "Relations",
	}

	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(payload); err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/_apis/wit/workitemsbatch?api-version=%s", c.projectBaseURL(), apiVersion)
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	var resp struct {
		Value []WorkItem `json:"value"`
	}
	if err := c.doRequest(req, &resp); err != nil {
		return nil, err
	}

	return resp.Value, nil
}

func (c *Client) patchWorkItem(id int, ops []patchOperation) (WorkItem, error) {
	url := fmt.Sprintf("%s/_apis/wit/workitems/%d?api-version=%s", c.projectBaseURL(), id, apiVersion)
	return c.submitPatchRequest(url, ops)
}

func (c *Client) submitPatchRequest(url string, ops []patchOperation) (WorkItem, error) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(ops); err != nil {
		return WorkItem{}, err
	}

	req, err := http.NewRequest(http.MethodPatch, url, &buf)
	if err != nil {
		return WorkItem{}, err
	}
	req.Header.Set("Content-Type", "application/json-patch+json")

	var wi WorkItem
	if err := c.doRequest(req, &wi); err != nil {
		return WorkItem{}, err
	}
	return wi, nil
}

func (c *Client) doRequest(req *http.Request, out interface{}) error {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Basic "+basicAuthToken(c.pat))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		return fmt.Errorf("azdo api error: %s: %s", resp.Status, string(body))
	}

	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) projectBaseURL() string {
	return fmt.Sprintf("%s/%s", c.organizationURL, url.PathEscape(c.project))
}

type patchOperation struct {
	Op    string      `json:"op"`
	Path  string      `json:"path"`
	Value interface{} `json:"value"`
}

func buildFieldPatch(fields map[string]interface{}) []patchOperation {
	ops := make([]patchOperation, 0, len(fields))
	for key, value := range fields {
		ops = append(ops, patchOperation{
			Op:    "add",
			Path:  fmt.Sprintf("/fields/%s", key),
			Value: value,
		})
	}
	return ops
}

type workItemBatchRequest struct {
	IDs    []int    `json:"ids"`
	Fields []string `json:"fields,omitempty"`
	Expand string   `json:"$expand,omitempty"`
}

type iterationNode struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Path       string            `json:"path"`
	Attributes map[string]string `json:"attributes"`
	Children   []iterationNode   `json:"children"`
}

func flattenIterationNode(node iterationNode, dest *[]Iteration) {
	iter := Iteration{
		ID:        node.ID,
		Name:      node.Name,
		Path:      node.Path,
		TimeFrame: node.Attributes["timeFrame"],
	}

	if start, ok := node.Attributes["startDate"]; ok {
		if t, err := time.Parse(time.RFC3339, start); err == nil {
			iter.StartDate = &t
		}
	}
	if finish, ok := node.Attributes["finishDate"]; ok {
		if t, err := time.Parse(time.RFC3339, finish); err == nil {
			iter.FinishDate = &t
		}
	}
	if iter.TimeFrame == "current" {
		iter.IsCurrent = true
	}
	*dest = append(*dest, iter)

	for _, child := range node.Children {
		flattenIterationNode(child, dest)
	}
}

func basicAuthToken(pat string) string {
	// Username is blank per Azure DevOps PAT guidelines.
	return base64.StdEncoding.EncodeToString([]byte(":" + pat))
}
