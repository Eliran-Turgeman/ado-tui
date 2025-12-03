package azdo

import "time"

// WorkItemRelation describes a relation attached to a work item.
type WorkItemRelation struct {
	Rel        string                 `json:"rel"`
	URL        string                 `json:"url"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
}

// IdentityRef mirrors Azure DevOps identity references (e.g., AssignedTo).
type IdentityRef struct {
	DisplayName string `json:"displayName"`
	UniqueName  string `json:"uniqueName"`
	ID          string `json:"id"`
}

// WorkItemFields captures the subset of fields needed by the TUI.
type WorkItemFields struct {
	Title         string      `json:"System.Title"`
	State         string      `json:"System.State"`
	WorkItemType  string      `json:"System.WorkItemType"`
	AssignedTo    IdentityRef `json:"System.AssignedTo"`
	IterationPath string      `json:"System.IterationPath"`
	Description   string      `json:"System.Description"`
}

// WorkItem represents a single Azure DevOps work item.
type WorkItem struct {
	ID        int                `json:"id"`
	Rev       int                `json:"rev"`
	Fields    WorkItemFields     `json:"fields"`
	Relations []WorkItemRelation `json:"relations,omitempty"`
	URL       string             `json:"url"`
}

// WorkItemRef is a lightweight reference returned by WIQL queries.
type WorkItemRef struct {
	ID  int    `json:"id"`
	URL string `json:"url"`
}

// Iteration represents a sprint/iteration.
type Iteration struct {
	ID         string     `json:"id,omitempty"`
	Name       string     `json:"name"`
	Path       string     `json:"path"`
	StartDate  *time.Time `json:"startDate,omitempty"`
	FinishDate *time.Time `json:"finishDate,omitempty"`
	TimeFrame  string     `json:"timeFrame,omitempty"`
	IsCurrent  bool       `json:"isCurrent,omitempty"`
}
