package model

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/ndy40/cairn/internal/clipboard"
	"github.com/ndy40/cairn/internal/fetcher"
	"github.com/ndy40/cairn/internal/search"
	"github.com/ndy40/cairn/internal/store"
)

// AppState represents the active interaction mode.
type AppState int

const (
	StateBrowse AppState = iota
	StateSearch
	StateAdd
	StateConfirmDelete
	StateTagFilter
	StateArchive
	StateEdit
)

// Internal tea.Msg types.

type bookmarksLoadedMsg struct{ bookmarks []*store.Bookmark }
type archivedBookmarksLoadedMsg struct{ bookmarks []*store.Bookmark }
type bookmarkDeletedMsg struct{ id int64 }
type bookmarkUpdatedMsg struct{}
type deleteErrorMsg struct{ err error }
type archiveSweptMsg struct {
	archived, deleted int
	err               error
}
type fetchSaveResultMsg struct {
	fetchErr bool
	isDup    bool
	err      error
}

// App is the root bubbletea model.
type App struct {
	store  *store.Store
	state  AppState
	width  int
	height int

	// Sub-models.
	browse  BrowseModel
	srch    SearchModel
	add     AddModel
	archive ArchiveModel

	// archivePolicy is applied once, in the background, when the TUI starts.
	archivePolicy store.ArchivePolicy

	// All bookmarks in memory (source of truth for searching).
	allBookmarks    []*store.Bookmark
	activeTagFilter []string
	tagFilterModel  TagFilterModel

	// Confirm-delete state.
	deleteID    int64
	deleteTitle string
	cancelState AppState // state to resume when edit/delete is cancelled

	// Edit state.
	editModel     EditModel
	editID        int64
	editOrigURL   string
	editOrigTitle string

	// Footer status message (transient).
	footerMsg string

	// Help overlay.
	showHelp bool
}

// New creates a new App model with the given store and archive policy. The
// policy is applied in the background once the TUI has started.
func New(s *store.Store, policy store.ArchivePolicy) App {
	return App{
		store:         s,
		state:         StateBrowse,
		browse:        newBrowseModel(),
		add:           newAddModel(),
		archive:       newArchiveModel(),
		archivePolicy: policy,
	}
}

// Init loads bookmarks from the store and, when auto-archiving is on, then
// runs the archive sweep in the background. The sweep is sequenced after the
// first load so that load can never land after (and overwrite) the reload the
// sweep triggers.
func (a App) Init() tea.Cmd {
	if a.archivePolicy.ArchiveAfterDays <= 0 {
		return loadBookmarks(a.store)
	}
	return tea.Sequence(loadBookmarks(a.store), sweepArchive(a.store, a.archivePolicy))
}

// Update handles all incoming messages.
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		listH := msg.Height - 2 // subtract footer row
		a.browse.setSize(msg.Width, listH)
		a.srch.setSize(msg.Width, listH-2)
		return a, nil

	case bookmarksLoadedMsg:
		a.allBookmarks = msg.bookmarks
		if a.state == StateSearch {
			// Keep the user's search results rather than resetting the list.
			a.browse.load(a.twoStageSearch(a.srch.term()))
		} else {
			a.browse.load(applyTagFilter(msg.bookmarks, a.activeTagFilter))
		}
		return a, nil

	case archiveSweptMsg:
		if msg.err != nil {
			a.footerMsg = "Archive check failed: " + msg.err.Error()
			return a, nil
		}
		if msg.archived == 0 && msg.deleted == 0 {
			return a, nil
		}
		a.footerMsg = sweepSummary(msg.archived, msg.deleted)
		if a.state == StateArchive {
			return a, tea.Batch(loadBookmarks(a.store), loadArchivedBookmarks(a.store))
		}
		return a, loadBookmarks(a.store)

	case fetchSaveResultMsg:
		switch {
		case msg.isDup:
			a.add.setStatus("Already bookmarked")
		case msg.err != nil:
			a.add.setStatus("Error: " + msg.err.Error())
		case msg.fetchErr:
			a.state = StateBrowse
			return a, loadBookmarks(a.store)
		default:
			a.state = StateBrowse
			return a, loadBookmarks(a.store)
		}
		return a, nil

	case archivedBookmarksLoadedMsg:
		a.archive.load(msg.bookmarks)
		a.archive.setSize(a.width, a.height-2)
		return a, nil

	case bookmarkUpdatedMsg:
		if a.state == StateArchive {
			// Refresh the archive list and the browse list: a restore moves a
			// bookmark out of the archive and back into the active list.
			return a, tea.Batch(loadArchivedBookmarks(a.store), loadBookmarks(a.store))
		}
		return a, loadBookmarks(a.store)

	case bookmarkDeletedMsg:
		a.state = StateBrowse
		return a, loadBookmarks(a.store)

	case deleteErrorMsg:
		a.footerMsg = "Delete failed: " + msg.err.Error()
		a.state = StateBrowse
		return a, nil

	case openURLErrMsg:
		a.footerMsg = "Could not open: " + msg.err.Error()
		return a, nil

	case tea.KeyMsg:
		a.footerMsg = ""

		// Global quit.
		if msg.String() == "ctrl+c" {
			return a, tea.Quit
		}

		// Help overlay toggle.
		if a.showHelp {
			a.showHelp = false
			return a, nil
		}
		if msg.String() == "f1" || msg.String() == "ctrl+g" {
			a.showHelp = true
			return a, nil
		}
		if msg.String() == "?" && (a.state == StateBrowse || a.state == StateSearch) {
			a.showHelp = true
			return a, nil
		}

		// Global Ctrl+P — paste from clipboard.
		if msg.String() == "ctrl+p" && (a.state == StateBrowse || a.state == StateSearch) {
			text, err := clipboard.Read()
			if err != nil {
				a.footerMsg = err.Error()
				return a, nil
			}
			a.add = newAddModel()
			a.add.setURL(text)
			a.state = StateAdd
			return a, a.add.Init()
		}

		switch a.state {
		case StateBrowse:
			return a.updateBrowse(msg)
		case StateSearch:
			return a.updateSearch(msg)
		case StateAdd:
			return a.updateAdd(msg)
		case StateConfirmDelete:
			return a.updateConfirmDelete(msg)
		case StateTagFilter:
			return a.updateTagFilter(msg)
		case StateArchive:
			return a.updateArchive(msg)
		case StateEdit:
			return a.updateEdit(msg)
		}
	}

	// Delegate non-key messages to active sub-models.
	switch a.state {
	case StateBrowse:
		bm, cmd := a.browse.Update(msg)
		a.browse = bm
		return a, cmd
	case StateSearch:
		sm, cmd := a.srch.Update(msg)
		a.srch = sm
		return a, cmd
	case StateTagFilter:
		tf, cmd := a.tagFilterModel.Update(msg)
		a.tagFilterModel = tf
		return a, cmd
	case StateArchive:
		ar, cmd := a.archive.Update(msg)
		a.archive = ar
		return a, cmd
	case StateEdit:
		em, cmd := a.editModel.Update(msg)
		a.editModel = em
		return a, cmd
	}
	return a, nil
}

func (a App) updateBrowse(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "/":
		a.state = StateSearch
		a.srch = newSearchModel(a.allBookmarks)
		a.srch.setSize(a.width, a.height-4)
		return a, a.srch.Init()
	case "p":
		if sel := a.browse.selected(); sel != nil {
			id := sel.ID
			permanent := !sel.IsPermanent
			return a, func() tea.Msg {
				if err := a.store.SetPermanent(id, permanent); err != nil {
					return deleteErrorMsg{err: err}
				}
				return bookmarkUpdatedMsg{}
			}
		}
		return a, nil
	case "e":
		if sel := a.browse.selected(); sel != nil {
			a.editModel = newEditModel(sel)
			a.editID = sel.ID
			a.editOrigURL = sel.URL
			a.editOrigTitle = sel.Title
			a.state = StateEdit
			return a, textinput.Blink
		}
		return a, nil
	case "t":
		a.tagFilterModel = newTagFilterModel(a.allBookmarks, a.activeTagFilter)
		a.tagFilterModel = a.tagFilterModel.setSize(a.width, a.height-4)
		a.state = StateTagFilter
		return a, nil
	case "a":
		a.state = StateArchive
		return a, loadArchivedBookmarks(a.store)
	case "enter":
		if sel := a.browse.selected(); sel != nil {
			return a, openBookmarkCmd(a.store, sel)
		}
		return a, nil
	default:
		bm, cmd := a.browse.Update(msg)
		a.browse = bm
		if a.browse.deleteRequested {
			if sel := a.browse.selected(); sel != nil {
				a.deleteID = sel.ID
				a.deleteTitle = sel.Title
				a.state = StateConfirmDelete
				a.browse.deleteRequested = false
			}
		}
		return a, cmd
	}
}

func (a App) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		a.state = StateBrowse
		a.browse.load(a.allBookmarks)
		return a, nil
	case "enter":
		if sel := a.browse.selected(); sel != nil {
			return a, openBookmarkCmd(a.store, sel)
		}
		return a, nil
	// Arrow and page keys navigate the filtered list without leaving the search input.
	case "up", "down", "pgup", "pgdown", "home", "end":
		bm, cmd := a.browse.Update(msg)
		a.browse = bm
		return a, cmd
	case "ctrl+e":
		if sel := a.browse.selected(); sel != nil {
			a.editModel = newEditModel(sel)
			a.editID = sel.ID
			a.editOrigURL = sel.URL
			a.editOrigTitle = sel.Title
			a.cancelState = StateSearch
			a.state = StateEdit
			return a, textinput.Blink
		}
		return a, nil
	case "ctrl+d":
		if sel := a.browse.selected(); sel != nil {
			a.deleteID = sel.ID
			a.deleteTitle = sel.Title
			a.cancelState = StateSearch
			a.state = StateConfirmDelete
		}
		return a, nil
	default:
		sm, cmd := a.srch.Update(msg)
		a.srch = sm
		// Two-stage search: FTS5 pre-filter then fuzzy ranking.
		filtered := a.twoStageSearch(a.srch.term())
		a.browse.load(filtered)
		return a, cmd
	}
}

// twoStageSearch applies the active tag filter, then fuzzy ranks the results.
//
// Fuzzy matching (search.Search) is case-insensitive and matches a subsequence
// anywhere in a field, so it finds terms that appear mid-word (e.g. "tau" in
// "Restaurant"). We deliberately do NOT pre-filter with FTS5 first: FTS5 matches
// tokens only by prefix ("tau*"), so it silently drops mid-word matches, and its
// ranking is discarded anyway. Gating on it can only lose recall.
func (a *App) twoStageSearch(term string) []*store.Bookmark {
	base := applyTagFilter(a.allBookmarks, a.activeTagFilter)
	if term == "" {
		return base
	}
	return search.Search(term, base)
}

// applyTagFilter returns bookmarks matching any of the selected tags (OR logic).
// Returns the full slice unchanged when no tags are selected.
func applyTagFilter(bookmarks []*store.Bookmark, tags []string) []*store.Bookmark {
	if len(tags) == 0 {
		return bookmarks
	}
	tagSet := make(map[string]bool, len(tags))
	for _, t := range tags {
		tagSet[t] = true
	}
	var out []*store.Bookmark
	for _, b := range bookmarks {
		for _, bt := range b.Tags {
			if tagSet[bt] {
				out = append(out, b)
				break
			}
		}
	}
	return out
}

func (a App) updateAdd(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		a.state = StateBrowse
		return a, nil
	case "enter":
		rawURL := a.add.URL()
		if rawURL == "" {
			a.add.setStatus("Please enter a URL")
			return a, nil
		}
		rawTags := store.NormaliseTagsFromString(a.add.Tags())
		return a, fetchAndSave(a.store, rawURL, rawTags)
	default:
		am, cmd := a.add.Update(msg)
		a.add = am
		return a, cmd
	}
}

func (a App) updateArchive(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		a.state = StateBrowse
		return a, nil
	case "r":
		if sel := a.archive.selected(); sel != nil {
			id := sel.ID
			return a, func() tea.Msg {
				if err := a.store.RestoreByID(id); err != nil {
					return deleteErrorMsg{err: err}
				}
				return bookmarkUpdatedMsg{}
			}
		}
		return a, nil
	default:
		ar, cmd := a.archive.Update(msg)
		a.archive = ar
		if a.archive.restoreRequested {
			a.archive.restoreRequested = false
			if sel := a.archive.selected(); sel != nil {
				id := sel.ID
				return a, func() tea.Msg {
					if err := a.store.RestoreByID(id); err != nil {
						return deleteErrorMsg{err: err}
					}
					return bookmarkUpdatedMsg{}
				}
			}
		}
		return a, cmd
	}
}

func (a App) updateTagFilter(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// While the user is typing a search query, pass all keys straight through.
	if a.tagFilterModel.IsFiltering() {
		tf, cmd := a.tagFilterModel.Update(msg)
		a.tagFilterModel = tf
		return a, cmd
	}
	switch msg.String() {
	case "esc", "t":
		a.activeTagFilter = a.tagFilterModel.SelectedTags()
		a.state = StateBrowse
		a.browse.load(applyTagFilter(a.allBookmarks, a.activeTagFilter))
		return a, nil
	case "c":
		tf, cmd := a.tagFilterModel.Update(msg)
		a.tagFilterModel = tf
		a.activeTagFilter = nil
		a.browse.load(a.allBookmarks)
		a.state = StateBrowse
		return a, cmd
	default:
		tf, cmd := a.tagFilterModel.Update(msg)
		a.tagFilterModel = tf
		return a, cmd
	}
}

func (a App) updateConfirmDelete(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "enter":
		id := a.deleteID
		a.cancelState = StateBrowse
		a.state = StateBrowse
		return a, func() tea.Msg {
			if _, err := a.store.DeleteByID(id); err != nil {
				return deleteErrorMsg{err: err}
			}
			return bookmarkDeletedMsg{id: id}
		}
	case "n", "esc":
		a.state = a.takeCancelState()
		return a, nil
	}
	return a, nil
}

// takeCancelState returns the state to resume when a modal is cancelled
// (search if it was opened from search, otherwise browse) and resets it.
func (a *App) takeCancelState() AppState {
	st := a.cancelState
	a.cancelState = StateBrowse
	return st
}

func (a App) updateEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		// Validate title before accepting the save.
		title := a.editModel.Title()
		if title == "" {
			a.editModel.titleErr = "Title cannot be empty"
			return a, nil
		}
		a.editModel.titleErr = ""

		id := a.editID
		tags := a.editModel.Tags()
		url := a.editModel.URL()
		origURL := a.editOrigURL
		origTitle := a.editOrigTitle
		titleChanged := title != origTitle
		a.cancelState = StateBrowse
		a.state = StateBrowse
		return a, func() tea.Msg {
			patch := store.BookmarkPatch{
				Tags: &tags,
			}
			if url != "" && url != origURL {
				patch.URL = &url
				// Re-fetch title from the new URL only when the user has not
				// manually edited the title themselves.
				if !titleChanged {
					fetchedTitle, _, _ := fetcher.Fetch(url)
					if fetchedTitle != "" {
						patch.Title = &fetchedTitle
					}
				}
			}
			// Always persist a manual title change.
			if titleChanged {
				patch.Title = &title
			}
			if err := a.store.UpdateFields(id, patch); err != nil {
				return deleteErrorMsg{err: err}
			}
			return bookmarkUpdatedMsg{}
		}
	case "esc":
		a.state = a.takeCancelState()
		return a, nil
	default:
		em, cmd := a.editModel.Update(msg)
		a.editModel = em
		return a, cmd
	}
}

// ── View ──────────────────────────────────────────────────────────────────────

var (
	footerStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("240")).
			PaddingLeft(1)

	errorFooterStyle = footerStyle.Foreground(lipgloss.Color("196"))

	modalStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62")).
			Padding(1, 2).
			Width(66)

	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("62")).
			MarginBottom(1)

	dimStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	searchBarStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, true, false).
			BorderForeground(lipgloss.Color("62")).
			Padding(0, 1)
)

func (a App) View() string {
	if a.showHelp {
		return a.helpView()
	}
	switch a.state {
	case StateAdd:
		return a.addView()
	case StateConfirmDelete:
		return a.confirmDeleteView()
	case StateSearch:
		return a.searchView()
	case StateTagFilter:
		return a.tagFilterView()
	case StateArchive:
		return a.archiveView()
	case StateEdit:
		return a.editView()
	default:
		return a.browseView()
	}
}

func (a App) footer(text string) string {
	if a.footerMsg != "" {
		return errorFooterStyle.Render(a.footerMsg)
	}
	return footerStyle.Render(text)
}

func (a App) browseView() string {
	filterLine := ""
	if fs := filterStatusLine(a.activeTagFilter); fs != "" {
		filterLine = "\n" + footerStyle.Render(fs)
	}
	return a.browse.View() + filterLine + "\n" +
		a.footer("[/] Search  [Ctrl+P] Add  [Enter] Open  [e] Edit  [d] Delete  [p] Pin  [t] Tags  [a] Archive  [?/F1] Help  [Ctrl+C] Quit")
}

func (a App) archiveView() string {
	return a.archive.View() + "\n" +
		footerStyle.Render("[r] Restore  [Esc] Back  [Ctrl+C] Quit")
}

func (a App) tagFilterView() string {
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center,
		modalStyle.Render(a.tagFilterModel.View()))
}

func (a App) searchView() string {
	bar := searchBarStyle.Width(a.width - 2).Render(a.srch.inputView())
	var listView string
	if a.srch.term() != "" && len(a.browse.list.Items()) == 0 {
		listView = a.srch.noResultsView()
	} else {
		listView = a.browse.View()
	}
	footer := footerStyle.Render("[Esc] Clear  [Enter] Open  [Ctrl+E] Edit  [Ctrl+D] Delete  [Ctrl+P] Add  [Ctrl+C] Quit")
	return bar + "\n" + listView + "\n" + footer
}

func (a App) addView() string {
	content := headerStyle.Render("Add Bookmark") + "\n" +
		a.add.View() + "\n\n" +
		dimStyle.Render("[Enter] Save  [Esc] Cancel  [F1] Help")
	modal := modalStyle.Render(content)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, modal)
}

func (a App) editView() string {
	content := headerStyle.Render("Edit Tags") + "\n" +
		a.editModel.View() + "\n\n" +
		dimStyle.Render("[Enter] Save  [Esc] Cancel  [F1] Help")
	modal := modalStyle.Render(content)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, modal)
}

func (a App) confirmDeleteView() string {
	title := a.deleteTitle
	if len([]rune(title)) > 50 {
		runes := []rune(title)
		title = string(runes[:47]) + "..."
	}
	content := headerStyle.Render("Delete Bookmark") + "\n" +
		fmt.Sprintf("Delete «%s»?\n\n", title) +
		dimStyle.Render("[y/Enter] Confirm Delete  [n/Esc] Cancel")
	modal := modalStyle.Render(content)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, modal)
}

func (a App) helpView() string {
	content := headerStyle.Render("Keyboard Shortcuts") + "\n\n" +
		"Browse Mode\n" +
		"  /          Enter search\n" +
		"  Ctrl+P     Add bookmark from clipboard\n" +
		"  Enter      Open selected in browser\n" +
		"  e          Edit tags on selected bookmark\n" +
		"  d, Delete  Delete selected bookmark\n" +
		"  p          Toggle permanent (pin) flag\n" +
		"  t          Open tag filter overlay\n" +
		"  a          Open archive view\n" +
		"  j / ↓      Move down\n" +
		"  k / ↑      Move up\n" +
		"  g          Jump to top\n" +
		"  G          Jump to bottom\n\n" +
		"Tag Filter Overlay\n" +
		"  j / ↓      Move down\n" +
		"  k / ↑      Move up\n" +
		"  Space/Enter Toggle selected tag\n" +
		"  c          Clear all tag filters\n" +
		"  Esc / t    Close overlay\n\n" +
		"Archive View\n" +
		"  r          Restore selected bookmark\n" +
		"  Esc        Return to browse\n\n" +
		"Search Mode\n" +
		"  Type       Filter in real time\n" +
		"  Esc        Clear search, return to browse\n" +
		"  Ctrl+A     Clear search term\n" +
		"  Enter      Open selected result\n" +
		"  Ctrl+E     Edit selected result\n" +
		"  Ctrl+D     Delete selected result\n\n" +
		"Add Mode\n" +
		"  Tab        Next field (URL → Tags)\n" +
		"  Enter      Save bookmark\n" +
		"  Esc        Cancel\n\n" +
		"Delete Confirmation\n" +
		"  y, Enter   Confirm deletion\n" +
		"  n, Esc     Cancel\n\n" +
		"Global\n" +
		"  F1         Toggle this help\n" +
		"  Ctrl+G     Toggle this help (fallback)\n" +
		"  ?          Toggle this help (browse/search)\n" +
		"  Ctrl+C     Quit\n\n" +
		dimStyle.Render("Press any key to close")
	box := modalStyle.Width(72).Render(content)
	return lipgloss.Place(a.width, a.height, lipgloss.Center, lipgloss.Center, box)
}

// ── Commands ──────────────────────────────────────────────────────────────────

// openBookmarkCmd opens the bookmark URL in the default browser and reloads
// the bookmark list on success.
//
// Flow:
//  1. openURLRaw(url) — starts the browser process
//  2. On success: returns loadBookmarks(s)() — reloads the list
//
// On browser start failure, openURLErrMsg is returned.
func openBookmarkCmd(s *store.Store, b *store.Bookmark) tea.Cmd {
	return func() tea.Msg {
		if err := openURLRaw(b.URL); err != nil {
			return openURLErrMsg{err: err}
		}
		return loadBookmarks(s)()
	}
}

// sweepArchive applies the archive policy off the UI goroutine.
func sweepArchive(s *store.Store, p store.ArchivePolicy) tea.Cmd {
	return func() tea.Msg {
		archived, deleted, err := s.ApplyArchivePolicy(p)
		return archiveSweptMsg{archived: archived, deleted: deleted, err: err}
	}
}

// sweepSummary describes a finished archive sweep for the footer.
func sweepSummary(archived, deleted int) string {
	var parts []string
	if archived > 0 {
		parts = append(parts, fmt.Sprintf("%d bookmark(s) archived", archived))
	}
	if deleted > 0 {
		parts = append(parts, fmt.Sprintf("%d archived bookmark(s) deleted", deleted))
	}
	return strings.Join(parts, ", ")
}

func loadBookmarks(s *store.Store) tea.Cmd {
	return func() tea.Msg {
		bookmarks, _ := s.List()
		return bookmarksLoadedMsg{bookmarks: bookmarks}
	}
}

func loadArchivedBookmarks(s *store.Store) tea.Cmd {
	return func() tea.Msg {
		bookmarks, _ := s.ListArchived()
		return archivedBookmarksLoadedMsg{bookmarks: bookmarks}
	}
}

func fetchAndSave(s *store.Store, rawURL string, tags []string) tea.Cmd {
	return func() tea.Msg {
		title, description, fetchErr := fetcher.Fetch(rawURL)
		_, insertErr := s.Insert(rawURL, title, description, tags)
		if insertErr != nil {
			if insertErr == store.ErrDuplicate {
				return fetchSaveResultMsg{isDup: true}
			}
			return fetchSaveResultMsg{err: insertErr}
		}
		return fetchSaveResultMsg{fetchErr: fetchErr != nil}
	}
}
