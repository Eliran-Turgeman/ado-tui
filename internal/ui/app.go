package ui

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"azdo-tui/internal/azdo"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const defaultWIQL = `
SELECT TOP 200 [System.Id], [System.Title], [System.State], [System.WorkItemType], [System.IterationPath]
FROM WorkItems
WHERE [System.TeamProject] = @project
ORDER BY [System.ChangedDate] DESC
`

const shortcutsHelp = "N: New | E: Edit | S: Change State | M: Move Iteration | L: Link | P: PBI+Tasks | /: Search | F: Filter | R: Refresh | Q: Quit"

var htmlTagPattern = regexp.MustCompile(`(?s)<[^>]+>`)

// FilterState tracks the active filters for the work item list.
type FilterState struct {
	State     string
	Iteration string
	Search    string
}

// App owns the TUI and orchestrates data loading and UI updates.
type App struct {
	client     *azdo.Client
	app        *tview.Application
	pages      *tview.Pages
	workTable  *tview.Table
	detailView *tview.TextView
	filterBar  *tview.TextView
	statusBar  *tview.TextView

	workItems  []azdo.WorkItem
	iterations []azdo.Iteration
	filters    FilterState
	statusMsg  string

	focusables []tview.Primitive
	focusIndex int
}

// NewApp constructs a new TUI application.
func NewApp(client *azdo.Client) *App {
	return &App{
		client: client,
		app:    tview.NewApplication(),
		pages:  tview.NewPages(),
	}
}

// Run boots the UI and begins handling events.
func (a *App) Run() error {
	a.initUI()
	go a.loadIterations()
	go a.loadWorkItems()
	return a.app.Run()
}

func (a *App) initUI() {
	a.workTable = tview.NewTable().
		SetSelectable(true, false).
		SetFixed(1, 0)
	a.workTable.SetSelectedFunc(func(row int, column int) {
		a.showWorkItemDetails(row)
	})
	a.workTable.SetSelectionChangedFunc(func(row int, column int) {
		a.showWorkItemDetails(row)
	})

	a.detailView = tview.NewTextView().
		SetDynamicColors(true).
		SetWrap(true).
		SetScrollable(true)

	a.filterBar = tview.NewTextView().
		SetDynamicColors(true)
	a.statusBar = tview.NewTextView().
		SetDynamicColors(true)

	mainColumns := tview.NewFlex().
		AddItem(a.workTable, 0, 2, true).
		AddItem(a.detailView, 0, 3, false)

	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.filterBar, 1, 0, false).
		AddItem(mainColumns, 0, 1, true).
		AddItem(a.statusBar, 1, 0, false)

	a.pages.AddPage("main", root, true, true)

	a.app.SetRoot(a.pages, true)
	a.focusables = []tview.Primitive{a.workTable, a.detailView}
	a.app.SetFocus(a.workTable)
	a.setStatus("Loading data...")
	a.updateFilterBar()

	a.app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch {
		case event.Key() == tcell.KeyTab:
			a.cycleFocus()
			return nil
		case event.Rune() == 'q':
			a.app.Stop()
			return nil
		case event.Rune() == 'r':
			go a.loadWorkItems()
			return nil
		case event.Rune() == 's':
			a.promptStateChange()
			return nil
		case event.Rune() == 'm':
			a.promptMoveIteration()
			return nil
		case event.Rune() == 'n':
			a.promptNewWorkItem()
			return nil
		case event.Rune() == 'j':
			a.moveSelection(1)
			return nil
		case event.Rune() == 'k':
			a.moveSelection(-1)
			return nil
		case event.Rune() == 'l':
			a.promptLinkWorkItems()
			return nil
		case event.Rune() == 'p':
			a.promptQuickPBIWithTasks()
			return nil
		case event.Rune() == '/':
			a.promptTextFilter()
			return nil
		case event.Rune() == 'f':
			a.promptFilterDialog()
			return nil
		case event.Rune() == 'e':
			a.promptEditFields()
			return nil
		case event.Key() == tcell.KeyEnter:
			if wi := a.currentSelection(); wi != nil {
				a.app.SetFocus(a.detailView)
			}
			return nil
		}
		return event
	})

	a.updateStatusBarHelp()
}

func (a *App) moveSelection(delta int) {
	total := a.workTable.GetRowCount()
	if total <= 1 {
		return
	}
	row, col := a.workTable.GetSelection()
	row += delta
	if row < 1 {
		row = 1
	}
	if row >= total {
		row = total - 1
	}
	a.workTable.Select(row, col)
}

func (a *App) cycleFocus() {
	if len(a.focusables) == 0 {
		return
	}
	a.focusIndex = (a.focusIndex + 1) % len(a.focusables)
	a.app.SetFocus(a.focusables[a.focusIndex])
}

func (a *App) updateStatusBarHelp() {
	a.renderStatusBar()
}

func (a *App) updateFilterBar() {
	state := a.filters.State
	if state == "" {
		state = "All"
	}
	iter := a.filters.Iteration
	if iter == "" {
		iter = "All Iterations"
	}
	search := a.filters.Search
	if search == "" {
		search = "None"
	}
	a.filterBar.SetText(fmt.Sprintf("[yellow]State:[white] %s   [yellow]Iteration:[white] %s   [yellow]Search:[white] %s", state, iter, search))
}

func (a *App) setStatus(msg string) {
	a.app.QueueUpdateDraw(func() {
		a.statusMsg = msg
		a.renderStatusBar()
	})
}

func (a *App) renderStatusBar() {
	text := shortcutsHelp
	if a.statusMsg != "" {
		text = fmt.Sprintf("%s  |  %s", shortcutsHelp, a.statusMsg)
	}
	a.statusBar.SetText(text)
}

func (a *App) loadWorkItems() {
	a.setStatus("Loading work items...")
	items, err := a.client.ListWorkItemsByWiql(defaultWIQL)
	if err != nil {
		a.showError(fmt.Sprintf("Failed to load work items: %v", err))
		return
	}

	a.app.QueueUpdateDraw(func() {
		a.workItems = items
		a.refreshWorkItemTable()
		if len(items) == 0 {
			a.detailView.SetText("No work items found.")
		}
		a.setStatus("Work items loaded.")
	})
}

func (a *App) loadIterations() {
	a.setStatus("Loading iterations...")
	iters, err := a.client.ListIterations()
	if err != nil {
		a.showError(fmt.Sprintf("Failed to load iterations: %v", err))
		return
	}

	// Keep a stable order for display.
	sort.SliceStable(iters, func(i, j int) bool {
		return strings.ToLower(iters[i].Path) < strings.ToLower(iters[j].Path)
	})

	a.app.QueueUpdateDraw(func() {
		a.iterations = iters
		a.setStatus("Iterations loaded.")
	})
}

func (a *App) refreshWorkItemTable() {
	a.workTable.Clear()
	headers := []string{"ID", "Type", "Title", "State", "Iteration"}
	for col, header := range headers {
		cell := tview.NewTableCell(fmt.Sprintf("[yellow]%s", header)).
			SetSelectable(false)
		a.workTable.SetCell(0, col, cell)
	}

	items := a.filteredWorkItems()
	for i, wi := range items {
		row := i + 1
		a.workTable.SetCell(row, 0, tview.NewTableCell(fmt.Sprintf("%d", wi.ID)))
		a.workTable.SetCell(row, 1, tview.NewTableCell(wi.Fields.WorkItemType))
		a.workTable.SetCell(row, 2, tview.NewTableCell(wi.Fields.Title))
		a.workTable.SetCell(row, 3, tview.NewTableCell(wi.Fields.State))
		a.workTable.SetCell(row, 4, tview.NewTableCell(wi.Fields.IterationPath))
	}

	if len(items) > 0 {
		a.workTable.Select(1, 0)
		a.showWorkItemDetails(1)
	}
}

func (a *App) filteredWorkItems() []azdo.WorkItem {
	var out []azdo.WorkItem
	searchLower := strings.ToLower(a.filters.Search)

	for _, wi := range a.workItems {
		if a.filters.State != "" && !strings.EqualFold(wi.Fields.State, a.filters.State) {
			continue
		}
		if a.filters.Iteration != "" && !strings.EqualFold(wi.Fields.IterationPath, a.filters.Iteration) {
			continue
		}
		if searchLower != "" && !strings.Contains(strings.ToLower(wi.Fields.Title), searchLower) {
			continue
		}
		out = append(out, wi)
	}
	return out
}

func (a *App) showWorkItemDetails(row int) {
	items := a.filteredWorkItems()
	idx := row - 1
	if idx < 0 || idx >= len(items) {
		return
	}
	wi := items[idx]
	assigned := wi.Fields.AssignedTo.DisplayName
	if assigned == "" {
		assigned = "Unassigned"
	}

	desc := cleanDescription(wi.Fields.Description)
	relations := relationSummary(wi.Relations)

	detail := fmt.Sprintf("[yellow]ID:[white] %d\n[yellow]Title:[white] %s\n[yellow]State:[white] %s\n[yellow]Type:[white] %s\n[yellow]Assigned:[white] %s\n[yellow]Iteration:[white] %s\n\n[yellow]Description:[white]\n%s\n\n[yellow]Links:[white] %s",
		wi.ID,
		wi.Fields.Title,
		wi.Fields.State,
		wi.Fields.WorkItemType,
		assigned,
		wi.Fields.IterationPath,
		desc,
		strings.Join(relations, ", "))

	a.detailView.SetText(detail)
}

func (a *App) currentSelection() *azdo.WorkItem {
	row, _ := a.workTable.GetSelection()
	items := a.filteredWorkItems()
	idx := row - 1
	if idx < 0 || idx >= len(items) {
		return nil
	}
	return &items[idx]
}

func (a *App) promptStateChange() {
	wi := a.currentSelection()
	if wi == nil {
		a.showError("Select a work item first.")
		return
	}

	states := stateOptionsForType(wi.Fields.WorkItemType)
	currentIndex := 0
	for i, s := range states {
		if strings.EqualFold(s, wi.Fields.State) {
			currentIndex = i
			break
		}
	}

	form := tview.NewForm()
	form.SetBorder(true).SetTitle(" Change State ")

	form.AddDropDown("State", states, currentIndex, nil)
	form.AddButton("Save", func() {
		_, option := form.GetFormItem(0).(*tview.DropDown).GetCurrentOption()
		a.closeModal()
		go a.changeState(wi.ID, option)
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetCancelFunc(func() { a.closeModal() })

	a.showModal(form, 60, 7)
}

func (a *App) changeState(id int, state string) {
	a.setStatus(fmt.Sprintf("Updating state to %s...", state))
	_, err := a.client.UpdateWorkItemFields(id, map[string]interface{}{
		"System.State": state,
	})
	if err != nil {
		a.showError(fmt.Sprintf("Failed to update state: %v", err))
		return
	}
	a.setStatus("State updated. Refreshing...")
	a.loadWorkItems()
}

func (a *App) promptMoveIteration() {
	wi := a.currentSelection()
	if wi == nil {
		a.showError("Select a work item first.")
		return
	}
	if len(a.iterations) == 0 {
		go a.loadIterations()
		a.showError("Iterations not loaded yet.")
		return
	}

	options := make([]string, len(a.iterations))
	selected := 0
	for i, iter := range a.iterations {
		options[i] = iter.Path
		if iter.Path == wi.Fields.IterationPath {
			selected = i
		}
	}

	form := tview.NewForm()
	form.SetBorder(true).SetTitle(" Move to Iteration ")
	form.AddDropDown("Iteration", options, selected, nil)
	form.AddButton("Move", func() {
		_, option := form.GetFormItem(0).(*tview.DropDown).GetCurrentOption()
		a.closeModal()
		go func() {
			a.setStatus(fmt.Sprintf("Moving to %s...", option))
			_, err := a.client.MoveWorkItemToIteration(wi.ID, option)
			if err != nil {
				a.showError(fmt.Sprintf("Failed to move work item: %v", err))
				return
			}
			a.setStatus("Iteration updated. Refreshing...")
			a.loadWorkItems()
		}()
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetCancelFunc(func() { a.closeModal() })

	a.showModal(form, 60, 8)
}

func (a *App) promptNewWorkItem() {
	types := []string{"Product Backlog Item", "Task", "Bug"}
	selectedType := types[0]
	titleInput := tview.NewInputField().SetLabel("Title").SetFieldWidth(50)
	descInput := tview.NewTextArea()
	descInput.SetLabel("Description")
	descInput.SetBorder(true)
	descInput.SetSize(5, 0)
	parentInput := tview.NewInputField().SetLabel("Parent/Related ID").SetFieldWidth(20)

	form := tview.NewForm().
		AddDropDown("Type", types, 0, func(option string, index int) {
			selectedType = option
		}).
		AddFormItem(titleInput).
		AddFormItem(descInput).
		AddFormItem(parentInput)
	form.SetBorder(true).SetTitle(" New Work Item ")

	form.AddButton("Create", func() {
		title := strings.TrimSpace(titleInput.GetText())
		if title == "" {
			a.showError("Title is required.")
			return
		}
		description := descInput.GetText()
		parent := strings.TrimSpace(parentInput.GetText())
		a.closeModal()

		go func() {
			a.setStatus("Creating work item...")
			wi, err := a.client.CreateWorkItem(selectedType, map[string]interface{}{
				"System.Title":       title,
				"System.Description": description,
			})
			if err != nil {
				a.showError(fmt.Sprintf("Failed to create work item: %v", err))
				return
			}

			if parent != "" {
				if parentID, err := strconv.Atoi(parent); err == nil {
					linkType := "System.LinkTypes.Hierarchy-Reverse"
					if _, err := a.client.LinkWorkItems(wi.ID, parentID, linkType); err != nil {
						a.showError(fmt.Sprintf("Work item created but linking failed: %v", err))
					}
				}
			}

			a.setStatus(fmt.Sprintf("Created work item %d. Refreshing...", wi.ID))
			a.loadWorkItems()
		}()
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetCancelFunc(func() { a.closeModal() })

	a.showModal(form, 70, 12)
}

func (a *App) promptLinkWorkItems() {
	wi := a.currentSelection()
	if wi == nil {
		a.showError("Select a work item first.")
		return
	}

	targetIDInput := tview.NewInputField().SetLabel("Target ID").SetFieldWidth(20)
	linkTypes := []string{
		"System.LinkTypes.Related",
		"System.LinkTypes.Hierarchy-Forward",
		"System.LinkTypes.Hierarchy-Reverse",
	}
	selectedLink := linkTypes[0]

	form := tview.NewForm().
		AddFormItem(targetIDInput).
		AddDropDown("Link Type", linkTypes, 0, func(option string, index int) {
			selectedLink = option
		})
	form.SetBorder(true).SetTitle(" Link Work Item ")

	form.AddButton("Link", func() {
		target := strings.TrimSpace(targetIDInput.GetText())
		targetID, err := strconv.Atoi(target)
		if err != nil {
			a.showError("Target ID must be a number.")
			return
		}
		a.closeModal()
		go func() {
			a.setStatus("Linking work items...")
			if _, err := a.client.LinkWorkItems(wi.ID, targetID, selectedLink); err != nil {
				a.showError(fmt.Sprintf("Failed to link: %v", err))
				return
			}
			a.setStatus("Link created. Refreshing...")
			a.loadWorkItems()
		}()
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetCancelFunc(func() { a.closeModal() })

	a.showModal(form, 60, 10)
}

func (a *App) promptQuickPBIWithTasks() {
	pbiTitle := tview.NewInputField().SetLabel("PBI Title").SetFieldWidth(50)
	pbiDesc := tview.NewTextArea()
	pbiDesc.SetLabel("PBI Description")
	pbiDesc.SetBorder(true)
	pbiDesc.SetSize(5, 0)
	tasksInput := tview.NewInputField().SetLabel("Task Titles (comma separated)").SetFieldWidth(50)

	form := tview.NewForm().
		AddFormItem(pbiTitle).
		AddFormItem(pbiDesc).
		AddFormItem(tasksInput)
	form.SetBorder(true).SetTitle(" Quick PBI + Tasks ")

	form.AddButton("Create", func() {
		title := strings.TrimSpace(pbiTitle.GetText())
		if title == "" {
			a.showError("PBI title is required.")
			return
		}
		desc := pbiDesc.GetText()
		taskTitles := splitTasks(tasksInput.GetText())
		a.closeModal()

		go func() {
			a.setStatus("Creating PBI...")
			pbi, err := a.client.CreateWorkItem("Product Backlog Item", map[string]interface{}{
				"System.Title":       title,
				"System.Description": desc,
			})
			if err != nil {
				a.showError(fmt.Sprintf("Failed to create PBI: %v", err))
				return
			}
			for _, taskTitle := range taskTitles {
				task, err := a.client.CreateWorkItem("Task", map[string]interface{}{
					"System.Title": taskTitle,
				})
				if err != nil {
					a.showError(fmt.Sprintf("Created PBI %d but task creation failed: %v", pbi.ID, err))
					continue
				}
				_, _ = a.client.LinkWorkItems(task.ID, pbi.ID, "System.LinkTypes.Hierarchy-Reverse")
			}
			a.setStatus("Items created. Refreshing...")
			a.loadWorkItems()
		}()
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetCancelFunc(func() { a.closeModal() })

	a.showModal(form, 70, 12)
}

func (a *App) promptTextFilter() {
	input := tview.NewInputField().SetLabel("Search title").SetFieldWidth(40).SetText(a.filters.Search)
	form := tview.NewForm().
		AddFormItem(input)
	form.SetBorder(true).SetTitle(" Filter by Title ")

	form.AddButton("Apply", func() {
		a.filters.Search = strings.TrimSpace(input.GetText())
		a.updateFilterBar()
		a.closeModal()
		a.refreshWorkItemTable()
	})
	form.AddButton("Clear", func() {
		a.filters.Search = ""
		a.updateFilterBar()
		a.closeModal()
		a.refreshWorkItemTable()
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetCancelFunc(func() { a.closeModal() })

	a.showModal(form, 60, 8)
}

func (a *App) promptFilterDialog() {
	states := a.collectStates()
	states = append([]string{"All"}, states...)

	iterOptions := []string{"All"}
	for _, iter := range a.iterations {
		iterOptions = append(iterOptions, iter.Path)
	}

	selectedState := 0
	for i, val := range states {
		if strings.EqualFold(val, a.filters.State) {
			selectedState = i
			break
		}
	}
	selectedIter := 0
	for i, val := range iterOptions {
		if strings.EqualFold(val, a.filters.Iteration) {
			selectedIter = i
			break
		}
	}

	form := tview.NewForm()
	form.SetBorder(true).SetTitle(" Filters ")
	form.AddDropDown("State", states, selectedState, nil)
	form.AddDropDown("Iteration", iterOptions, selectedIter, nil)

	form.AddButton("Apply", func() {
		_, state := form.GetFormItem(0).(*tview.DropDown).GetCurrentOption()
		_, iter := form.GetFormItem(1).(*tview.DropDown).GetCurrentOption()
		if state == "All" {
			state = ""
		}
		if iter == "All" {
			iter = ""
		}
		a.filters.State = state
		a.filters.Iteration = iter
		a.updateFilterBar()
		a.refreshWorkItemTable()
		a.closeModal()
	})
	form.AddButton("Clear", func() {
		a.filters = FilterState{}
		a.updateFilterBar()
		a.refreshWorkItemTable()
		a.closeModal()
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetCancelFunc(func() { a.closeModal() })

	a.showModal(form, 60, 10)
}

func (a *App) promptEditFields() {
	wi := a.currentSelection()
	if wi == nil {
		a.showError("Select a work item first.")
		return
	}

	titleInput := tview.NewInputField().SetLabel("Title").SetFieldWidth(50).SetText(wi.Fields.Title)
	descInput := tview.NewTextArea()
	descInput.SetLabel("Description")
	descInput.SetBorder(true)
	descInput.SetSize(5, 0)
	descInput.SetText(wi.Fields.Description, false)

	form := tview.NewForm().
		AddFormItem(titleInput).
		AddFormItem(descInput)
	form.SetBorder(true).SetTitle(" Edit Work Item ")
	form.AddButton("Save", func() {
		title := strings.TrimSpace(titleInput.GetText())
		if title == "" {
			a.showError("Title cannot be empty.")
			return
		}
		desc := descInput.GetText()
		a.closeModal()
		go func() {
			a.setStatus("Saving changes...")
			if _, err := a.client.UpdateWorkItemFields(wi.ID, map[string]interface{}{
				"System.Title":       title,
				"System.Description": desc,
			}); err != nil {
				a.showError(fmt.Sprintf("Failed to save changes: %v", err))
				return
			}
			a.setStatus("Work item updated. Refreshing...")
			a.loadWorkItems()
		}()
	})
	form.AddButton("Cancel", func() { a.closeModal() })
	form.SetCancelFunc(func() { a.closeModal() })

	a.showModal(form, 70, 10)
}

func (a *App) showModal(content tview.Primitive, width, height int) {
	a.pages.RemovePage("modal")
	modal := tview.NewGrid().
		SetRows(0, height, 0).
		SetColumns(0, width, 0).
		AddItem(content, 1, 1, 1, 1, 0, 0, true)
	a.pages.AddPage("modal", modal, true, true)
	a.app.SetFocus(content)
}

func (a *App) closeModal() {
	a.pages.RemovePage("modal")
	a.app.SetFocus(a.workTable)
}

func (a *App) showError(message string) {
	a.app.QueueUpdateDraw(func() {
		a.pages.RemovePage("modal")
		modal := tview.NewModal().
			SetText(message).
			AddButtons([]string{"OK"}).
			SetDoneFunc(func(buttonIndex int, buttonLabel string) {
				a.pages.RemovePage("modal")
				a.app.SetFocus(a.workTable)
			})
		a.pages.AddPage("modal", modal, true, true)
	})
}

func cleanDescription(raw string) string {
	if raw == "" {
		return "(no description)"
	}
	txt := strings.ReplaceAll(raw, "<br>", "\n")
	txt = strings.ReplaceAll(txt, "<br/>", "\n")
	txt = strings.ReplaceAll(txt, "<p>", "")
	txt = strings.ReplaceAll(txt, "</p>", "\n\n")
	txt = htmlTagPattern.ReplaceAllString(txt, "")
	txt = html.UnescapeString(txt)
	txt = strings.TrimSpace(txt)
	if txt == "" {
		return "(no description)"
	}
	return txt
}

func relationSummary(rels []azdo.WorkItemRelation) []string {
	if len(rels) == 0 {
		return []string{"None"}
	}
	var out []string
	for _, rel := range rels {
		id := extractIDFromURL(rel.URL)
		if id != "" {
			out = append(out, fmt.Sprintf("%s -> %s", rel.Rel, id))
		} else {
			out = append(out, rel.Rel)
		}
	}
	return out
}

func extractIDFromURL(u string) string {
	parts := strings.Split(strings.TrimSuffix(u, "/"), "/")
	if len(parts) == 0 {
		return ""
	}
	last := parts[len(parts)-1]
	if _, err := strconv.Atoi(last); err != nil {
		return ""
	}
	return last
}

func (a *App) collectStates() []string {
	seen := map[string]struct{}{}
	var states []string
	for _, wi := range a.workItems {
		if wi.Fields.State == "" {
			continue
		}
		if _, ok := seen[wi.Fields.State]; !ok {
			seen[wi.Fields.State] = struct{}{}
			states = append(states, wi.Fields.State)
		}
	}
	sort.Strings(states)
	return states
}

func stateOptionsForType(typ string) []string {
	defaults := map[string][]string{
		"Task":                 {"New", "Active", "Resolved", "Closed"},
		"Bug":                  {"New", "Active", "Resolved", "Closed"},
		"Product Backlog Item": {"New", "Approved", "Committed", "Done"},
		"User Story":           {"New", "Active", "Resolved", "Closed"},
	}
	if states, ok := defaults[typ]; ok {
		return states
	}
	return []string{"New", "Active", "Resolved", "Closed"}
}

func splitTasks(raw string) []string {
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}
