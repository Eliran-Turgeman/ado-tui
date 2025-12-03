# azdo-tui

A terminal UI for Azure DevOps work items. The app uses `tview` for a split view: left pane lists work items, right pane shows details, and a bottom bar highlights shortcuts and status.

## Configuration

Set credentials via environment variables or a config file (env vars win):

- `AZDO_ORG_URL` (e.g. `https://dev.azure.com/myorg`)
- `AZDO_PROJECT` (e.g. `MyProject`)
- `AZDO_PAT` (Personal Access Token)

Optional config file at `~/.azdo-tui.json`:

```json
{
  "organization_url": "https://dev.azure.com/myorg",
  "project": "MyProject",
  "pat": "your-pat"
}
```

If required values are missing, the app prints a clear error and exits.

## Build & Run

```bash
go build ./cmd/azdo-tui
./azdo-tui
```

The module targets Go 1.24 (the go.mod sets the toolchain). If your installed Go is older, `go` will download the required toolchain automatically.

## Keybindings

- Navigation: arrow keys / `j` `k`, `Tab` to move focus, `Enter` focuses details
- Refresh: `r`
- Filters: `/` search title, `f` filter by state/iteration
- Actions: `n` new item, `e` edit, `s` change state, `m` move iteration, `l` link items, `p` quick PBI + tasks
- Quit: `q`

## Features

- Fetch and display work items via WIQL (default: recent items for the project)
- View details including fields, description, and relations
- Update state, edit fields, and move items across iterations
- Create items (with optional parent/related link) and link existing ones
- Quick flow to create a Product Backlog Item and tasks in one go
- Iteration cache fetched from Azure DevOps classification nodes
