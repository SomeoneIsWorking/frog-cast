package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"frog-cast/pkg/castapi"
)

// downloadsView shows what the instance is downloading, polled every few
// seconds while on screen: its qBittorrent torrents, which magnet links add
// to, and the films downloaded from web pages.
type downloadsView struct {
	s        *session
	content  fyne.CanvasObject
	torrents []castapi.TorrentStatus
	films    []castapi.Film
	list     *widget.List
	empty    fyne.CanvasObject
	stopPoll chan struct{}
}

// downloadRow is one torrent or film: title, progress, detail and, for a film
// not wholly downloaded, a stop or continue button.
type downloadRow struct {
	widget.BaseWidget
	title   *widget.Label
	bar     *thinBar
	detail  *widget.Label
	action  *widget.Button
	content fyne.CanvasObject
}

func newDownloadRow() *downloadRow {
	r := &downloadRow{}
	r.title = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	r.title.Truncation = fyne.TextTruncateEllipsis
	r.bar = newThinBar()
	r.detail = note("")
	r.detail.SizeName = theme.SizeNameCaptionText
	r.detail.Truncation = fyne.TextTruncateEllipsis
	r.action = widget.NewButtonWithIcon("", theme.MediaStopIcon(), nil)
	r.action.Importance = widget.LowImportance
	texts := container.New(layout.NewCustomPaddedVBoxLayout(-6), r.title, container.NewPadded(r.bar), r.detail)
	body := container.NewBorder(nil, nil, nil, container.NewCenter(r.action), texts)
	r.content = container.New(layout.NewCustomPaddedLayout(3, 3, 0, 0), compactCard(body))
	r.ExtendBaseWidget(r)
	return r
}

func (r *downloadRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(r.content)
}

func newDownloadsView(s *session) *downloadsView {
	v := &downloadsView{s: s}
	v.list = cardList(
		func() int { return len(v.torrents) + len(v.films) },
		func() fyne.CanvasObject { return newDownloadRow() },
		func(i widget.ListItemID, o fyne.CanvasObject) {
			r := o.(*downloadRow)
			if i < len(v.torrents) {
				v.showTorrent(r, v.torrents[i])
				return
			}
			v.showFilm(r, v.films[i-len(v.torrents)])
		},
	)
	v.list.OnSelected = func(i widget.ListItemID) {
		v.list.Unselect(i)
		if i < len(v.torrents) {
			v.openTorrent(v.torrents[i])
			return
		}
		v.openFilm(v.films[i-len(v.torrents)])
	}
	v.empty = emptyState(theme.DownloadIcon(), "No downloads",
		"Paste a magnet link above, or download a film from a web page's Cast options.")

	magnet := widget.NewEntry()
	magnet.SetPlaceHolder("Paste a magnet link")
	add := widget.NewButtonWithIcon("Add", theme.ContentAddIcon(), func() {
		m := strings.TrimSpace(magnet.Text)
		if m == "" {
			return
		}
		go func() {
			err := s.client.AddTorrent(m)
			fyne.Do(func() {
				if err != nil {
					s.ui.fail(err)
					return
				}
				magnet.SetText("")
				v.pollOnce()
			})
		}()
	})
	add.Importance = widget.HighImportance
	top := container.NewBorder(nil, nil, nil, add, magnet)
	v.content = container.NewBorder(container.NewVBox(top, section("ON "+strings.ToUpper(s.name))), nil, nil, nil, container.NewStack(v.list, v.empty))
	return v
}

func (v *downloadsView) showTorrent(r *downloadRow, t castapi.TorrentStatus) {
	r.title.SetText(t.Name)
	r.bar.SetValue(t.Progress)
	r.detail.SetText(fmt.Sprintf("Torrent · %s · %s · %s", t.State, fmtSpeed(t.DlSpeed), fmtEta(t.Eta)))
	r.action.Hide()
}

// openTorrent offers to remove a torrent, with its files or without.
func (v *downloadsView) openTorrent(t castapi.TorrentStatus) {
	remove := func(files bool) func() {
		return func() {
			v.run(func() error { return v.s.client.DeleteTorrent(t.Hash, files) })
		}
	}
	v.s.ui.showSheet("Delete "+t.Name+"?", caption("This removes the torrent from "+v.s.name+". Its files can stay or be deleted too."),
		sheetAction{label: "Cancel", importance: widget.LowImportance},
		sheetAction{label: "Keep files", tapped: remove(false)},
		sheetAction{label: "Delete files", importance: widget.DangerImportance, tapped: remove(true)},
	)
}

func (v *downloadsView) showFilm(r *downloadRow, f castapi.Film) {
	r.title.SetText(filmTitle(f))
	if f.Total > 0 {
		r.bar.SetValue(float64(f.Done) / float64(f.Total))
	} else {
		r.bar.SetValue(0)
	}
	r.detail.SetText(filmDetail(f))
	switch f.Status {
	case "INPROGRESS":
		r.action.SetIcon(theme.MediaStopIcon())
		r.action.Show()
	case "COMPLETED":
		r.action.Hide()
	default:
		r.action.SetIcon(theme.DownloadIcon())
		r.action.Show()
	}
	r.action.OnTapped = func() { v.setDownload(f, f.Status != "INPROGRESS") }
}

func filmTitle(f castapi.Film) string {
	if f.Title != "" {
		return f.Title
	}
	return f.URL
}

// filmDetail is a film's size and how far its download is.
func filmDetail(f castapi.Film) string {
	state := downloadState(f.Status)
	if f.Status != "COMPLETED" && f.Total > 0 {
		state = fmt.Sprintf("%s at %d%%", state, f.Done*100/f.Total)
	}
	if f.Casting {
		state += " · casting"
	}
	return "Film · " + fmtBytes(f.Size) + " · " + state
}

// openFilm offers what can be done with a film.
func (v *downloadsView) openFilm(f castapi.Film) {
	actions := []sheetAction{{label: "Delete", importance: widget.DangerImportance, tapped: func() { v.confirmDelete(f) }}}
	switch f.Status {
	case "INPROGRESS":
		actions = append(actions, sheetAction{label: "Stop", tapped: func() { v.setDownload(f, false) }})
	case "COMPLETED":
	default:
		actions = append(actions, sheetAction{label: "Continue", tapped: func() { v.setDownload(f, true) }})
	}
	actions = append(actions, sheetAction{label: "Cast", importance: widget.HighImportance, tapped: func() { v.s.web.showFilm(f) }})
	v.s.ui.showSheet(filmTitle(f), caption(filmDetail(f)), actions...)
}

func (v *downloadsView) confirmDelete(f castapi.Film) {
	v.s.ui.confirm("Delete "+filmTitle(f)+"?", "This deletes "+fmtBytes(f.Size)+" from "+v.s.name+".", "Delete", widget.DangerImportance, func() {
		v.run(func() error { return v.s.client.DeleteFilm(f.URL) })
	})
}

// setDownload continues or stops a film's download. A page whose links ran
// out may need opening here first.
func (v *downloadsView) setDownload(f castapi.Film, start bool) {
	req := castapi.FilmDownloadRequest{URL: f.URL, Start: start}
	v.run(func() error {
		err := v.s.client.SetFilmDownload(req)
		if errors.Is(err, castapi.ErrNeedsExtraction) {
			if _, err := v.s.web.extractHere(f.URL); err != nil {
				return err
			}
			err = v.s.client.SetFilmDownload(req)
		}
		return err
	})
}

// run does work on the instance, then shows the list as it is now.
func (v *downloadsView) run(work func() error) {
	go func() {
		err := work()
		fyne.Do(func() {
			if err != nil {
				v.s.ui.fail(err)
			}
			v.pollOnce()
		})
	}()
}

// downloadState names a download status for people.
func downloadState(status string) string {
	switch status {
	case "INPROGRESS":
		return "downloading"
	case "COMPLETED":
		return "downloaded"
	case "ERROR":
		return "failed"
	default:
		return strings.ToLower(status)
	}
}

func (v *downloadsView) setPolling(on bool) {
	if !on {
		if v.stopPoll != nil {
			close(v.stopPoll)
			v.stopPoll = nil
		}
		return
	}
	if v.stopPoll != nil {
		return
	}
	stop := make(chan struct{})
	v.stopPoll = stop
	v.pollOnce()
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				v.pollOnce()
			}
		}
	}()
}

// pollOnce reads both lists; one that fails (no qBittorrent configured, an
// older instance without a film list) shows as empty.
func (v *downloadsView) pollOnce() {
	go func() {
		torrents, _ := v.s.client.Torrents()
		films, _ := v.s.client.Films()
		fyne.Do(func() {
			v.torrents, v.films = torrents, films
			if len(torrents)+len(films) > 0 {
				v.empty.Hide()
			} else {
				v.empty.Show()
			}
			v.list.Refresh()
		})
	}()
}
