package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Sorting answers one question: "I grabbed this download by hand, so where does
// it go?" Sonarr and Radarr already know the answer. Their manual-import
// endpoint takes a folder, parses each file in it, matches every file against
// the library and reports the quality, the languages and any reason it would
// refuse. Handing it the folder and acting on the reply means the arr does the
// renaming (per its own naming config), the moving (to its own root folder) and
// the bookkeeping (its database learns about the file). Nothing here tries to
// reimplement that.
//
// The arr refuses for reasons that are usually right: the library already holds
// a better copy, or the title is not tracked at all. When that happens the
// dialog says so plainly and offers to do the move anyway -- same destination
// the arr named, same name its naming format renders, but nothing is overwritten
// and the arr is only asked to re-scan afterwards.

// ---- file classification ---------------------------------------------------

var sortVideoExts = map[string]bool{
	".mkv": true, ".mp4": true, ".m4v": true, ".avi": true, ".mov": true,
	".wmv": true, ".flv": true, ".mpg": true, ".mpeg": true, ".m2ts": true,
	".ts": true, ".webm": true, ".vob": true, ".divx": true, ".ogm": true,
	".rmvb": true, ".iso": true,
}

var sortSubtitleExts = map[string]bool{
	".srt": true, ".ass": true, ".ssa": true, ".sub": true, ".vtt": true,
	".idx": true, ".sup": true, ".sbv": true,
}

// classifySortFile decides what one file in a torrent is. "other" is not a
// failure: a torrent is full of .nfo, .jpg and .txt files that must be left
// where they are, and a sample clip is a video file that should be too.
func classifySortFile(rel string) (string, string) {
	lower := strings.ToLower(filepath.FromSlash(rel))
	ext := strings.ToLower(filepath.Ext(lower))
	stem := strings.TrimSuffix(filepath.Base(lower), ext)

	switch {
	case sortSubtitleExts[ext]:
		return "subtitle", ""
	case sortVideoExts[ext]:
		if strings.Contains(stem, "sample") || strings.Contains(stem, "trailer") {
			return "other", "sample clip"
		}
		return "video", ""
	}
	if ext == "" {
		return "other", "no extension"
	}
	return "other", strings.TrimPrefix(ext, ".") + " file"
}

func sortKindRank(kind string) int {
	switch kind {
	case "video":
		return 0
	case "subtitle":
		return 1
	}
	return 2
}

// SortFile is one file in the torrent as the sort dialog sees it.
type SortFile struct {
	Path   string  `json:"path"`
	Name   string  `json:"name"`
	Rel    string  `json:"rel"`
	Size   int64   `json:"size"`
	Kind   string  `json:"kind"` // video | subtitle | other
	Done   float64 `json:"done"`
	Reason string  `json:"reason,omitempty"`
}

func buildSortFiles(downloadDir string, files []TorrentFile) []SortFile {
	out := make([]SortFile, 0, len(files))
	for _, f := range files {
		rel := filepath.FromSlash(f.Name)
		kind, reason := classifySortFile(f.Name)
		out = append(out, SortFile{
			Path:   filepath.Join(downloadDir, rel),
			Name:   filepath.Base(rel),
			Rel:    rel,
			Size:   f.Length,
			Kind:   kind,
			Done:   f.PercentDone,
			Reason: reason,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ri, rj := sortKindRank(out[i].Kind), sortKindRank(out[j].Kind); ri != rj {
			return ri < rj
		}
		return out[i].Rel < out[j].Rel
	})
	return out
}

// sortFolder is the directory on disk holding the torrent's files. A single-file
// torrent lives directly in the download directory; everything else lives in a
// folder named after the torrent. Both are confirmed against the filesystem,
// because mediabridge runs on the same machine as the daemon and a wrong answer here
// would send the arr looking at the wrong folder.
func sortFolder(downloadDir, name string, files []TorrentFile) (string, bool) {
	if strings.TrimSpace(downloadDir) == "" {
		return "", false
	}
	candidate := filepath.Join(downloadDir, name)
	if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
		return candidate, true
	}
	if len(files) == 1 {
		if _, err := os.Stat(filepath.Join(downloadDir, filepath.FromSlash(files[0].Name))); err == nil {
			return downloadDir, true
		}
	}
	return candidate, false
}

// ---- the arr side of manual import -----------------------------------------

type arrImportMovie struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Year   int    `json:"year"`
	Path   string `json:"path"`
	TmdbID int    `json:"tmdbId"`
}

type arrImportSeries struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Year  int    `json:"year"`
	Path  string `json:"path"`
}

type arrImportEpisode struct {
	ID            int    `json:"id"`
	Title         string `json:"title"`
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	AirDate       string `json:"airDate"`
	HasFile       bool   `json:"hasFile"`
}

// SortRejection is one reason the arr will not import a file.
type SortRejection struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

type arrManualImport struct {
	Path         string             `json:"path"`
	Name         string             `json:"name"`
	Size         int64              `json:"size"`
	ReleaseGroup string             `json:"releaseGroup"`
	Quality      json.RawMessage    `json:"quality"`
	Languages    json.RawMessage    `json:"languages"`
	Movie        *arrImportMovie    `json:"movie"`
	Series       *arrImportSeries   `json:"series"`
	Episodes     []arrImportEpisode `json:"episodes"`
	SeasonNumber int                `json:"seasonNumber"`
	Rejections   []SortRejection    `json:"rejections"`
}

// arrParse is the reply from /parse, which works whether or not the title is in
// the library. It is the fallback that lets the dialog still name a destination
// when the arr has no match to offer.
type arrParse struct {
	Title string `json:"title"`
	Movie *struct {
		ID   int    `json:"id"`
		Path string `json:"path"`
	} `json:"movie"`
	Series *struct {
		ID   int    `json:"id"`
		Path string `json:"path"`
	} `json:"series"`
	ParsedMovieInfo struct {
		MovieTitle string `json:"movieTitle"`
		Year       int    `json:"year"`
		TmdbID     int    `json:"tmdbId"`
	} `json:"parsedMovieInfo"`
	ParsedEpisodeInfo struct {
		SeriesTitle    string `json:"seriesTitle"`
		SeasonNumber   int    `json:"seasonNumber"`
		EpisodeNumbers []int  `json:"episodeNumbers"`
		EpisodeTitle   string `json:"episodeTitle"`
		AirDate        string `json:"airDate"`
	} `json:"parsedEpisodeInfo"`
}

func (a *arrClient) manualImport(ctx context.Context, folder string) ([]arrManualImport, error) {
	q := url.Values{"folder": {folder}, "filterExistingFiles": {"false"}}
	var out []arrManualImport
	if err := a.get(ctx, "/manualimport", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *arrClient) parseName(ctx context.Context, name string) (arrParse, error) {
	var out arrParse
	q := url.Values{"title": {name}}
	if err := a.get(ctx, "/parse", q, &out); err != nil {
		return out, err
	}
	return out, nil
}

func (a *arrClient) naming(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := a.get(ctx, "/config/naming", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (a *arrClient) rootFolders(ctx context.Context) ([]string, error) {
	var out []struct {
		Path string `json:"path"`
	}
	if err := a.get(ctx, "/rootfolder", nil, &out); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(out))
	for _, r := range out {
		if p := strings.TrimSpace(r.Path); p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func (a *arrClient) mediaManagement(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := a.get(ctx, "/config/mediamanagement", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ensureExtraFiles turns on the arr's own extra-file import so a subtitle file
// rides along with the video, renamed to match. It is the arr's mechanism, not
// a second mover, which is the only way the subtitle ends up with exactly the
// same base name the arr chose.
func (a *arrClient) ensureExtraFiles(ctx context.Context) error {
	cfg, err := a.mediaManagement(ctx)
	if err != nil {
		return err
	}
	cfg["importExtraFiles"] = true

	want := []string{"srt", "sub", "ass", "ssa", "vtt"}
	have := map[string]bool{}
	for _, e := range strings.Split(fmt.Sprint(cfg["extraFileExtensions"]), ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			have[e] = true
		}
	}
	missing := make([]string, 0, len(want))
	for _, e := range want {
		if !have[e] {
			missing = append(missing, e)
		}
	}
	if len(missing) > 0 {
		cfg["extraFileExtensions"] = strings.Join(want, ",")
	}

	if err := a.put(ctx, "/config/mediamanagement/1", cfg, nil); err != nil {
		return err
	}
	return nil
}

type arrCommand struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Result  string `json:"result"`
	Message string `json:"message"`
	Body    struct {
		CompletionMessage string `json:"completionMessage"`
		IsWarning         bool   `json:"isWarning"`
	} `json:"body"`
}

func (a *arrClient) push(ctx context.Context, body any) (arrCommand, error) {
	var out arrCommand
	if err := a.post(ctx, "/command", body, &out); err != nil {
		return out, err
	}
	return out, nil
}

// waitCommand follows a queued command to its end. The arrs do imports on a
// background queue, so a completed HTTP call only means "accepted": the files
// have not moved yet, and the torrent must not be removed until they have.
func (a *arrClient) waitCommand(ctx context.Context, id int, timeout time.Duration) (arrCommand, error) {
	deadline := time.Now().Add(timeout)
	for {
		var c arrCommand
		if err := a.get(ctx, "/command/"+strconv.Itoa(id), nil, &c); err != nil {
			return c, err
		}
		switch strings.ToLower(c.Status) {
		case "completed":
			if strings.EqualFold(c.Result, "failed") {
				return c, errors.New(sortFirst(c.Message, c.Body.CompletionMessage, "the import failed"))
			}
			return c, nil
		case "failed", "aborted":
			return c, errors.New(sortFirst(c.Message, c.Body.CompletionMessage, c.Status))
		}
		if time.Now().After(deadline) {
			return c, fmt.Errorf("%s is still working on it", a.name)
		}
		select {
		case <-ctx.Done():
			return c, ctx.Err()
		case <-time.After(600 * time.Millisecond):
		}
	}
}

// importedPaths reads back where the arr actually put the files, so the dialog
// can report a real path rather than a predicted one.
func (a *arrClient) importedPaths(ctx context.Context, movieID, seriesID int) []string {
	var out []struct {
		Path string `json:"path"`
	}
	switch {
	case movieID > 0:
		if err := a.get(ctx, "/moviefile", url.Values{"movieId": {strconv.Itoa(movieID)}}, &out); err != nil {
			return nil
		}
	case seriesID > 0:
		if err := a.get(ctx, "/episodefile", url.Values{"seriesId": {strconv.Itoa(seriesID)}}, &out); err != nil {
			return nil
		}
	default:
		return nil
	}
	paths := make([]string, 0, len(out))
	for _, f := range out {
		if strings.TrimSpace(f.Path) != "" {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

// ---- naming ----------------------------------------------------------------

const (
	sortDefaultMovieFolder = "{Movie Title} ({Release Year})"
	sortDefaultMovieFile   = "{Movie Title} ({Release Year})"
	sortDefaultEpisodeFile = "S{season:00}E{episode:00} - {Episode Title}"
	sortDefaultSeasonDir   = "Season {season:00}"
)

type sortNaming struct {
	movieFolder    string
	movieFile      string
	episodeFile    string
	seasonFolder   string
	colonMode      string
	replaceIllegal bool
}

func parseSortNaming(cfg map[string]any) sortNaming {
	n := sortNaming{
		movieFolder:    sortFirst(sortStr(cfg, "movieFolderFormat"), sortDefaultMovieFolder),
		movieFile:      sortFirst(sortStr(cfg, "standardMovieFormat"), sortDefaultMovieFile),
		episodeFile:    sortFirst(sortStr(cfg, "standardEpisodeFormat"), sortDefaultEpisodeFile),
		seasonFolder:   sortFirst(sortStr(cfg, "seasonFolderFormat"), sortDefaultSeasonDir),
		colonMode:      colonModeOf(cfg["colonReplacementFormat"]),
		replaceIllegal: sortBool(cfg, "replaceIllegalCharacters"),
	}
	return n
}

// colonModeOf normalises the two spellings of the same setting: Sonarr stores
// an enum number, Radarr the name.
func colonModeOf(v any) string {
	switch t := v.(type) {
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "delete":
			return "delete"
		case "dash":
			return "dash"
		case "spacedash":
			return "spaceDash"
		case "spacedashspace":
			return "spaceDashSpace"
		}
		return "smart"
	case float64:
		switch int(t) {
		case 0:
			return "delete"
		case 1:
			return "dash"
		case 2:
			return "spaceDash"
		case 3:
			return "spaceDashSpace"
		}
		return "smart"
	}
	return "smart"
}

// cleanSortName applies the two naming settings that change a title on disk:
// illegal characters and the colon, which no Windows path may contain.
// cleanMoveTitle turns a parser title into a human folder/file title. Some
// release names repeat the year, and Radarr can hand that repetition back, so
// collapse "2025 2025" before a single year suffix is added.
func cleanMoveTitle(title string, year int) string {
	s := strings.ReplaceAll(title, ".", " ")
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.Join(strings.Fields(s), " ")
	if year > 0 {
		y := strconv.Itoa(year)
		for strings.Contains(s, y+" "+y) {
			s = strings.ReplaceAll(s, y+" "+y, y)
		}
	}
	return strings.TrimSpace(s)
}

func moveBaseName(title string, year int, n sortNaming) string {
	base := cleanSortName(cleanMoveTitle(title, year), n)
	if year > 0 {
		suffix := fmt.Sprintf(" (%d)", year)
		if !strings.HasSuffix(base, suffix) {
			base += suffix
		}
	}
	return base
}

func cleanSortName(s string, n sortNaming) string {
	if !n.replaceIllegal {
		return strings.TrimSpace(s)
	}
	colon := "-"
	switch n.colonMode {
	case "delete":
		colon = ""
	case "dash":
		colon = "-"
	case "spaceDash":
		colon = " -"
	case "spaceDashSpace":
		colon = " - "
	}
	if n.colonMode == "smart" {
		s = strings.ReplaceAll(s, ": ", " - ")
		s = strings.ReplaceAll(s, ":", "-")
	} else {
		s = strings.ReplaceAll(s, ":", colon)
	}
	for _, bad := range []string{"\\", "/", "*", "?", "\"", "<", ">", "|"} {
		s = strings.ReplaceAll(s, bad, "")
	}
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimRight(strings.TrimSpace(s), " .")
}

// renderName fills the tokens a naming format uses. It is a preview helper and
// says so: any token it does not understand is returned to the caller so the
// dialog can admit the name is a guess instead of showing a wrong one.
func renderName(format string, vars map[string]string) (string, []string) {
	var missing []string
	out := format
	for i := 0; i < 32; i++ {
		open := strings.Index(out, "{")
		if open < 0 {
			break
		}
		closing := strings.Index(out[open:], "}")
		if closing < 0 {
			break
		}
		raw := out[open+1 : open+closing]
		name, pad := raw, ""
		if c := strings.Index(raw, ":"); c >= 0 {
			name, pad = raw[:c], raw[c+1:]
		}
		val, ok := vars[strings.ToLower(strings.TrimSpace(name))]
		if !ok {
			missing = append(missing, raw)
		} else if pad != "" {
			val = padNumber(val, pad)
		}
		out = out[:open] + val + out[open+closing+1:]
	}
	out = strings.TrimSpace(out)
	out = strings.TrimRight(out, " -")
	return strings.TrimSpace(out), missing
}

func padNumber(val, spec string) string {
	if len(spec) == 0 {
		return val
	}
	n, err := strconv.Atoi(strings.TrimSpace(val))
	if err != nil {
		return val
	}
	return fmt.Sprintf("%0*d", len(spec), n)
}

func movieVars(m arrImportMovie, quality, releaseGroup, folder string) map[string]string {
	title := sortFirst(m.Title, "Unknown")
	return map[string]string{
		"movie title":       title,
		"movie cleantitle":  title,
		"movie clean title": title,
		"title":             title,
		"original title":    title,
		"release year":      strconv.Itoa(m.Year),
		"quality full":      quality,
		"quality title":     quality,
		"release group":     releaseGroup,
		"movie folder":      folder,
	}
}

func episodeVars(seriesTitle string, ep arrImportEpisode, season int, quality, releaseGroup string) map[string]string {
	title := sortFirst(seriesTitle, "Unknown Series")
	return map[string]string{
		"series title":       title,
		"series cleantitle":  title,
		"series clean title": title,
		"season":             strconv.Itoa(season),
		"episode":            strconv.Itoa(ep.EpisodeNumber),
		"episode title":      ep.Title,
		"air-date":           ep.AirDate,
		"quality full":       quality,
		"quality title":      quality,
		"release group":      releaseGroup,
	}
}

// qualityName pulls the human name out of an arr quality blob.
func qualityName(raw json.RawMessage) string {
	var q struct {
		Quality struct {
			Name string `json:"name"`
		} `json:"quality"`
	}
	_ = json.Unmarshal(raw, &q)
	return q.Quality.Name
}

func languageNames(raw json.RawMessage) []string {
	var ls []struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(raw, &ls)
	out := make([]string, 0, len(ls))
	for _, l := range ls {
		if l.Name != "" {
			out = append(out, l.Name)
		}
	}
	return out
}

func sortFirst(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func sortStr(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func sortBool(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

func arrTitle(name string) string {
	switch strings.ToLower(name) {
	case "radarr":
		return "Radarr"
	case "sonarr":
		return "Sonarr"
	}
	return name
}

// ---- preview and apply -----------------------------------------------------

// SortMatch is what the arr made of one video file.
type SortMatch struct {
	Path          string          `json:"path"`
	Name          string          `json:"name"`
	Size          int64           `json:"size"`
	Matched       bool            `json:"matched"`
	MediaType     string          `json:"mediaType"` // movie | episode
	MovieID       int             `json:"movieId,omitempty"`
	SeriesID      int             `json:"seriesId,omitempty"`
	EpisodeIDs    []int           `json:"episodeIds,omitempty"`
	Title         string          `json:"title"`
	Year          int             `json:"year"`
	SeasonNumber  int             `json:"seasonNumber,omitempty"`
	EpisodeLabel  string          `json:"episodeLabel,omitempty"`
	QualityName   string          `json:"qualityName"`
	LanguageNames []string        `json:"languageNames,omitempty"`
	ReleaseGroup  string          `json:"releaseGroup"`
	DestFolder    string          `json:"destFolder"`
	FinalName     string          `json:"finalName"`
	NameApprox    bool            `json:"nameApprox"`
	Rejections    []SortRejection `json:"rejections,omitempty"`
	Blocked       bool            `json:"blocked"`
	// DestExists is the one thing that decides whether a sort is safe. If the
	// name the arr would give this file is already taken, the dialog says so
	// and offers to replace it, because silently picking a different name
	// leaves the library holding two copies of the same film.
	DestExists       bool   `json:"destExists"`
	DestExistingName string `json:"destExistingName,omitempty"`
	DestExistingSize int64  `json:"destExistingSize,omitempty"`

	quality   json.RawMessage
	languages json.RawMessage
}

// BlockedReason is the first reason the arr gave for refusing.
func (m SortMatch) BlockedReason() string {
	if len(m.Rejections) == 0 {
		return ""
	}
	return m.Rejections[0].Reason
}

// SortPreview is everything the dialog needs to show its one screen.
type SortPreview struct {
	TorrentID   int64       `json:"torrentId"`
	Name        string      `json:"name"`
	Hash        string      `json:"hash"`
	Folder      string      `json:"folder"`
	FolderFound bool        `json:"folderFound"`
	Labels      []string    `json:"labels"`
	PercentDone float64     `json:"percentDone"`
	Arr         string      `json:"arr"`
	Files       []SortFile  `json:"files"`
	Matches     []SortMatch `json:"matches"`
	ExtraFiles  bool        `json:"extraFiles"`
	Error       string      `json:"error,omitempty"`
}

// sortClients picks the arr or arrs worth asking. An explicit choice wins, then
// the download client's own label, which is how a torrent an arr added is
// marked. With neither hint both are asked and the one that recognised the
// release wins, which keeps a hand-grabbed film from being offered to Sonarr.
func (t *ArrTracker) sortClients(labels []string, which string) []*arrClient {
	enabled := func(name string) *arrClient {
		switch name {
		case "radarr":
			if t.radarr != nil && t.radarr.enabled() {
				return t.radarr
			}
		case "sonarr":
			if t.sonarr != nil && t.sonarr.enabled() {
				return t.sonarr
			}
		}
		return nil
	}

	switch strings.ToLower(strings.TrimSpace(which)) {
	case "radarr":
		if c := enabled("radarr"); c != nil {
			return []*arrClient{c}
		}
	case "sonarr":
		if c := enabled("sonarr"); c != nil {
			return []*arrClient{c}
		}
	}

	// The label is the only hint a download carries: whichever arr added it
	// wrote its own name there. Both spellings are matched, because Sonarr
	// tags its grabs "tv-sonarr" and Radarr tags them "radarr".
	//
	// Note this deliberately does not go through mediaTypeFromLabels: that
	// helper falls back to "movie" for anything it does not recognise, which
	// would send a hand-grabbed episode to Radarr and nowhere else.
	for _, l := range labels {
		low := strings.ToLower(l)
		if strings.Contains(low, "sonarr") {
			if c := enabled("sonarr"); c != nil {
				return []*arrClient{c}
			}
		}
		if strings.Contains(low, "radarr") {
			if c := enabled("radarr"); c != nil {
				return []*arrClient{c}
			}
		}
	}

	var out []*arrClient
	for _, name := range []string{"radarr", "sonarr"} {
		if c := enabled(name); c != nil {
			out = append(out, c)
		}
	}
	return out
}

// localSortPreview is the no-arr path: names are parsed from the files and
// written under library.movies / library.tv. It never touches an arr.
func localSortPreview(td TorrentDetails, lib LibraryConfig) (SortPreview, error) {
	preview := SortPreview{
		TorrentID:   td.ID,
		Name:        td.Name,
		Hash:        td.HashString,
		Labels:      td.Labels,
		PercentDone: td.PercentDone,
		Arr:         "local",
	}
	folder, found := sortFolder(td.DownloadDir, td.Name, td.Files)
	preview.Folder, preview.FolderFound = folder, found
	preview.Files = buildSortFiles(td.DownloadDir, td.Files)
	if td.PercentDone < 1 {
		preview.Error = sortIncomplete(td.PercentDone).Error()
		return preview, nil
	}

	movies := strings.TrimSpace(lib.Movies)
	tv := strings.TrimSpace(lib.TV)
	if movies == "" && tv == "" {
		preview.Error = "no library configured: set library.movies and/or library.tv"
		return preview, nil
	}
	naming := sortNaming{
		movieFolder: sortDefaultMovieFolder, movieFile: sortDefaultMovieFile,
		episodeFile: sortDefaultEpisodeFile, seasonFolder: sortDefaultSeasonDir,
		colonMode: "smart", replaceIllegal: true,
	}
	for _, f := range preview.Files {
		if f.Kind != "video" {
			continue
		}
		parsed := cleanReleaseName(f.Name)
		m := SortMatch{Path: f.Path, Name: f.Name, Size: f.Size, Matched: true, ReleaseGroup: ""}
		if parsed.Title == "" {
			parsed.Title = strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
		}
		ext := filepath.Ext(f.Name)
		if parsed.IsTV {
			if tv == "" {
				preview.Error = "library.tv is not configured for " + f.Name
				return preview, nil
			}
			m.MediaType = "episode"
			m.Title = parsed.Title
			m.SeasonNumber = parsed.Season
			label := fmt.Sprintf("S%02d", parsed.Season)
			if parsed.Episode > 0 {
				label = fmt.Sprintf("%sE%02d", label, parsed.Episode)
			}
			m.EpisodeLabel = label
			base := cleanSortName(cleanMoveTitle(parsed.Title, 0), naming)
			m.FinalName = strings.TrimSpace(base+" "+label) + ext
			m.DestFolder = filepath.Join(tv, cleanSortName(parsed.Title, naming), fmt.Sprintf("Season %02d", parsed.Season))
		} else {
			if movies == "" {
				preview.Error = "library.movies is not configured for " + f.Name
				return preview, nil
			}
			m.MediaType = "movie"
			m.Title = parsed.Title
			m.Year = parsed.Year
			base := moveBaseName(parsed.Title, parsed.Year, naming)
			m.FinalName = base + ext
			m.DestFolder = filepath.Join(movies, base)
		}
		if m.DestFolder != "" && m.FinalName != "" {
			if info, err := os.Stat(filepath.Join(m.DestFolder, m.FinalName)); err == nil && !info.IsDir() {
				m.DestExists = true
				m.DestExistingName = m.FinalName
				m.DestExistingSize = info.Size()
			}
		}
		preview.Matches = append(preview.Matches, m)
	}
	if len(preview.Matches) == 0 {
		preview.Error = "there are no video files to sort"
	}
	return preview, nil
}

func (s *server) rememberSortRoot(path string) {
	path = strings.TrimSpace(path)
	if path == "" || !filepath.IsAbs(path) {
		return
	}
	path = filepath.Clean(path)
	roots := []string{path}
	for _, old := range s.cfg.Library.RecentSortRoots {
		if filepath.Clean(old) != path && len(roots) < 8 {
			roots = append(roots, old)
		}
	}
	s.cfg.Library.RecentSortRoots = roots
	if s.configFile != "" {
		_ = saveJSON(s.configFile, s.cfg)
	}
}

func remapSortRoot(preview *SortPreview, lib LibraryConfig, root string) error {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "." || !filepath.IsAbs(root) {
		return errors.New("destination must be an absolute path")
	}
	if err := os.MkdirAll(root, 0755); err != nil {
		return fmt.Errorf("destination: %w", err)
	}
	for i := range preview.Matches {
		m := &preview.Matches[i]
		base := lib.Movies
		if m.MediaType == "episode" {
			base = lib.TV
		}
		base = strings.TrimSpace(base)
		if base == "" || m.DestFolder == "" {
			continue
		}
		rel, err := filepath.Rel(filepath.Clean(base), m.DestFolder)
		if err != nil || strings.HasPrefix(rel, "..") {
			rel = filepath.Base(m.DestFolder)
		}
		m.DestFolder = filepath.Join(root, rel)
	}
	return nil
}

func localSortApply(ctx context.Context, td TorrentDetails, req SortApplyRequest, lib LibraryConfig) (SortResult, error) {
	preview, err := localSortPreview(td, lib)
	if err != nil {
		return SortResult{}, err
	}
	if req.DestRoot != "" {
		if err := remapSortRoot(&preview, lib, req.DestRoot); err != nil {
			return SortResult{}, err
		}
	}
	if preview.Error != "" {
		return SortResult{}, errors.New(preview.Error)
	}
	want := map[string]bool{}
	for _, p := range req.Paths {
		if p = strings.ToLower(filepath.FromSlash(strings.TrimSpace(p))); p != "" {
			want[p] = true
		}
	}
	if len(want) == 0 {
		return SortResult{}, errors.New("no files selected")
	}
	var selected []SortMatch
	for _, m := range preview.Matches {
		if want[strings.ToLower(filepath.FromSlash(m.Path))] {
			selected = append(selected, m)
		}
	}
	if len(selected) == 0 {
		return SortResult{}, errors.New("none of the selected files belong to this download")
	}
	res := SortResult{Arr: "local", Engine: "move"}
	if err := sortMoveFiles(preview, selected, req, &res); err != nil {
		return res, err
	}
	res.Summary = sortSummary(preview, selected, req)
	return res, nil
}

// SortPreview reads a torrent and asks the arr what it makes of it. It never
// moves anything; it is the read-only half of the dialog.
// sortIncomplete explains why a download that is still running cannot be
// sorted. Transmission renames the file to <name>.part while it downloads, so
// the path the arr parsed does not exist on disk yet and any move fails.
func sortIncomplete(pct float64) error {
	return fmt.Errorf("this download is still at %d%%: Transmission keeps the file as .part until it finishes, so there is nothing to move yet", int(pct*100))
}

func (t *ArrTracker) SortPreview(ctx context.Context, td TorrentDetails, which string) (SortPreview, error) {
	if t == nil {
		return SortPreview{}, errors.New("no Radarr or Sonarr configured")
	}
	preview := SortPreview{
		TorrentID:   td.ID,
		Name:        td.Name,
		Hash:        td.HashString,
		Labels:      td.Labels,
		PercentDone: td.PercentDone,
	}
	folder, found := sortFolder(td.DownloadDir, td.Name, td.Files)
	preview.Folder, preview.FolderFound = folder, found
	preview.Files = buildSortFiles(td.DownloadDir, td.Files)

	// A running download has no file to sort yet: Transmission writes every
	// file as <name>.part and only renames it when the last piece lands, so the
	// path the arr reports is not the path on disk. Say that instead of letting
	// the move fail with "cannot find the file specified".
	if td.PercentDone < 1 {
		preview.Error = sortIncomplete(td.PercentDone).Error()
		return preview, nil
	}

	clients := t.sortClients(td.Labels, which)
	if len(clients) == 0 {
		preview.Error = "no Radarr or Sonarr configured"
		return preview, nil
	}

	var best []SortMatch
	bestName := ""
	bestScore := -1
	var firstErr error
	for _, c := range clients {
		matches, err := t.previewWith(ctx, c, folder, preview.Files)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		score := 0
		for _, m := range matches {
			if m.Matched {
				score++
			}
		}
		if score > bestScore {
			best, bestName, bestScore = matches, c.name, score
		}
	}

	preview.Arr = bestName
	preview.Matches = best
	if bestName == "" {
		if firstErr != nil {
			preview.Error = firstErr.Error()
		} else {
			preview.Error = "Radarr and Sonarr both refused to read this download"
		}
		return preview, nil
	}

	if len(preview.Files) > 0 {
		if client := t.byName(bestName); client != nil {
			if cfg, err := client.mediaManagement(ctx); err == nil {
				preview.ExtraFiles = sortBool(cfg, "importExtraFiles")
			}
		}
	}
	return preview, nil
}

func (t *ArrTracker) byName(name string) *arrClient {
	switch name {
	case "radarr":
		return t.radarr
	case "sonarr":
		return t.sonarr
	}
	return nil
}

// previewWith asks one arr about the folder and turns its reply into a match
// per video file. Files the arr did not report are still described, using the
// arr's own parser, so the dialog can offer a destination even when the title
// is not in the library.
func (t *ArrTracker) previewWith(ctx context.Context, c *arrClient, folder string, files []SortFile) ([]SortMatch, error) {
	var cands []arrManualImport
	var err error
	if folder != "" {
		cands, err = c.manualImport(ctx, folder)
		if err != nil {
			return nil, err
		}
	}

	byPath := make(map[string]arrManualImport, len(cands))
	for _, cand := range cands {
		byPath[strings.ToLower(filepath.FromSlash(cand.Path))] = cand
	}

	naming := sortNaming{movieFolder: sortDefaultMovieFolder, movieFile: sortDefaultMovieFile,
		episodeFile: sortDefaultEpisodeFile, seasonFolder: sortDefaultSeasonDir, colonMode: "smart", replaceIllegal: true}
	if cfg, err := c.naming(ctx); err == nil {
		naming = parseSortNaming(cfg)
	}
	roots, _ := c.rootFolders(ctx)
	root := ""
	if len(roots) > 0 {
		root = roots[0]
	}

	var out []SortMatch
	for _, f := range files {
		if f.Kind != "video" {
			continue
		}
		m := SortMatch{Path: f.Path, Name: f.Name, Size: f.Size}
		cand, ok := byPath[strings.ToLower(filepath.FromSlash(f.Path))]

		if ok {
			m.quality, m.languages = cand.Quality, cand.Languages
			m.ReleaseGroup = cand.ReleaseGroup
			m.QualityName = qualityName(cand.Quality)
			m.LanguageNames = languageNames(cand.Languages)
			m.Rejections = cand.Rejections
			for _, r := range cand.Rejections {
				if strings.EqualFold(r.Type, "permanent") || strings.EqualFold(r.Type, "temporary") {
					m.Blocked = true
				}
			}
			switch {
			case cand.Movie != nil:
				m.Matched = true
				m.MediaType = "movie"
				m.MovieID = cand.Movie.ID
				m.Title = cand.Movie.Title
				m.Year = cand.Movie.Year
				m.DestFolder = cand.Movie.Path
			case cand.Series != nil && len(cand.Episodes) > 0:
				m.Matched = true
				m.MediaType = "episode"
				m.SeriesID = cand.Series.ID
				m.Title = cand.Series.Title
				m.SeasonNumber = cand.SeasonNumber
				for _, e := range cand.Episodes {
					m.EpisodeIDs = append(m.EpisodeIDs, e.ID)
				}
				m.EpisodeLabel = episodeLabel(cand.Episodes)
				seasonName, _ := renderName(naming.seasonFolder, map[string]string{"season": strconv.Itoa(cand.SeasonNumber)})
				m.DestFolder = filepath.Join(cand.Series.Path, seasonName)
			}
		}

		if m.Matched {
			var vars map[string]string
			var format string
			if m.MediaType == "movie" {
				vars = movieVars(arrImportMovie{Title: m.Title, Year: m.Year}, m.QualityName, m.ReleaseGroup, filepath.Dir(m.DestFolder))
				format = naming.movieFile
			} else {
				ep := arrImportEpisode{EpisodeNumber: 0}
				if cand.Episodes != nil && len(cand.Episodes) > 0 {
					ep = cand.Episodes[0]
				}
				vars = episodeVars(m.Title, ep, m.SeasonNumber, m.QualityName, m.ReleaseGroup)
				format = naming.episodeFile
			}
			name, missing := renderName(format, vars)
			name = cleanSortName(name, naming)
			ext := filepath.Ext(m.Name)
			if name == "" {
				name = strings.TrimSuffix(m.Name, ext)
			}
			m.FinalName = name + ext
			m.NameApprox = len(missing) > 0
		} else {
			// The arr has no match. Its parser still knows what the file is
			// called, which is all a plain move needs.
			p, perr := c.parseName(ctx, f.Name)
			if perr != nil {
				parsed := cleanReleaseName(f.Name)
				m.Title = sortFirst(parsed.Title, strings.TrimSuffix(f.Name, filepath.Ext(f.Name)))
				m.Year = parsed.Year
				m.MediaType = "movie"
				if c.name == "sonarr" {
					m.MediaType = "episode"
				}
			} else if c.name == "radarr" {
				m.MediaType = "movie"
				m.Title = sortFirst(p.ParsedMovieInfo.MovieTitle, strings.TrimSuffix(f.Name, filepath.Ext(f.Name)))
				m.Year = p.ParsedMovieInfo.Year
			} else {
				m.MediaType = "episode"
				m.Title = sortFirst(p.ParsedEpisodeInfo.SeriesTitle, strings.TrimSuffix(f.Name, filepath.Ext(f.Name)))
				m.SeasonNumber = p.ParsedEpisodeInfo.SeasonNumber
				m.EpisodeLabel = episodeNumberLabel(p.ParsedEpisodeInfo.SeasonNumber, p.ParsedEpisodeInfo.EpisodeNumbers)
			}
			if p.Movie != nil {
				m.MovieID = p.Movie.ID
				m.DestFolder = p.Movie.Path
			}
			if p.Series != nil {
				m.SeriesID = p.Series.ID
				seasonName, _ := renderName(naming.seasonFolder, map[string]string{"season": strconv.Itoa(m.SeasonNumber)})
				m.DestFolder = filepath.Join(p.Series.Path, seasonName)
			}
			if m.DestFolder == "" {
				base := moveBaseName(m.Title, m.Year, naming)
				if c.name == "sonarr" {
					seasonName, _ := renderName(naming.seasonFolder, map[string]string{"season": strconv.Itoa(m.SeasonNumber)})
					m.DestFolder = filepath.Join(root, base, seasonName)
				} else {
					m.DestFolder = filepath.Join(root, base)
				}
			}
			ext := filepath.Ext(m.Name)
			if m.MediaType == "episode" {
				base := cleanSortName(cleanMoveTitle(m.Title, 0), naming)
				if m.EpisodeLabel != "" {
					base = strings.TrimSpace(base + " " + m.EpisodeLabel)
				}
				m.FinalName = sortFirst(base, strings.TrimSuffix(m.Name, ext)) + ext
			} else {
				m.FinalName = sortFirst(moveBaseName(m.Title, m.Year, naming), strings.TrimSuffix(m.Name, ext)) + ext
			}
			m.NameApprox = true
		}

		// Does the name the arr would use already exist? mediabridge runs beside
		// the arrs, so this is the same disk they will write to.
		if m.DestFolder != "" && m.FinalName != "" {
			if fi, err := os.Stat(filepath.Join(m.DestFolder, m.FinalName)); err == nil && !fi.IsDir() {
				m.DestExists = true
				m.DestExistingName = fi.Name()
				m.DestExistingSize = fi.Size()
			}
		}
		out = append(out, m)
	}
	return out, nil
}

func episodeLabel(eps []arrImportEpisode) string {
	if len(eps) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("S%02dE%02d", eps[0].SeasonNumber, eps[0].EpisodeNumber))
	if len(eps) > 1 {
		b.WriteString(fmt.Sprintf("+%d", len(eps)-1))
	}
	if t := strings.TrimSpace(eps[0].Title); t != "" {
		b.WriteString(" - " + t)
	}
	return b.String()
}

func episodeNumberLabel(season int, numbers []int) string {
	if season == 0 && len(numbers) == 0 {
		return ""
	}
	parts := make([]string, 0, len(numbers))
	for _, n := range numbers {
		parts = append(parts, fmt.Sprintf("E%02d", n))
	}
	return fmt.Sprintf("S%02d%s", season, strings.Join(parts, ""))
}

// ---- apply -----------------------------------------------------------------

// SortApplyRequest is the dialog's decision.
type SortApplyRequest struct {
	TorrentID int64 `json:"torrentId"`
	// Arr forces a specific app; empty means "whichever the preview chose".
	Arr string `json:"arr"`
	// Engine is "arr" (let the arr import it) or "move" (mediabridge moves it).
	Engine string   `json:"engine"`
	Paths  []string `json:"paths"`
	// Copy leaves the source in place; it is only meaningful for "move".
	Copy bool `json:"copy"`
	// Override replaces a file that already sits at the destination. It is
	// off by default because it destroys the file it replaces, and the dialog
	// only offers it once it has told the user exactly what is there.
	Override        bool `json:"override"`
	IncludeSubtitle bool `json:"includeSubtitle"`
	RemoveTorrent   bool `json:"removeTorrent"`
	DeleteData      bool `json:"deleteData"`
	// DestRoot overrides the configured library root for this sort only.
	DestRoot string `json:"destRoot"`
}

// SortMove is one file that ended up somewhere new.
type SortMove struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// SortResult reports what actually happened, which the dialog shows verbatim.
type SortResult struct {
	Arr       string     `json:"arr"`
	Engine    string     `json:"engine"`
	Moved     []SortMove `json:"moved,omitempty"`
	Replaced  []string   `json:"replaced,omitempty"`
	CommandID int        `json:"commandId,omitempty"`
	Summary   string     `json:"summary"`
	Warnings  []string   `json:"warnings,omitempty"`
	// Error repeats a failure for the dialog, which reads the JSON body rather
	// than showing the bare status code.
	Error          string `json:"error,omitempty"`
	TorrentRemoved bool   `json:"torrentRemoved"`
}

// SortApply carries out the dialog's decision. The preview is recomputed here
// rather than trusted from the request: the client picks from what the arr
// reported, and no media id, quality or path is ever taken from the request.
func (t *ArrTracker) SortApply(ctx context.Context, td TorrentDetails, req SortApplyRequest) (SortResult, error) {
	preview, err := t.SortPreview(ctx, td, req.Arr)
	if err != nil {
		return SortResult{}, err
	}
	if preview.Arr == "" {
		if preview.Error != "" {
			return SortResult{}, errors.New(preview.Error)
		}
		return SortResult{}, errors.New("no Radarr or Sonarr configured")
	}
	client := t.byName(preview.Arr)
	if client == nil {
		return SortResult{}, fmt.Errorf("%s is not configured", arrTitle(preview.Arr))
	}

	want := map[string]bool{}
	for _, p := range req.Paths {
		if p = strings.ToLower(filepath.FromSlash(strings.TrimSpace(p))); p != "" {
			want[p] = true
		}
	}
	if len(want) == 0 {
		return SortResult{}, errors.New("no files selected")
	}
	var selected []SortMatch
	for _, m := range preview.Matches {
		if want[strings.ToLower(filepath.FromSlash(m.Path))] {
			selected = append(selected, m)
		}
	}
	if len(selected) == 0 {
		return SortResult{}, errors.New("none of the selected files belong to this download")
	}

	res := SortResult{Arr: preview.Arr, Engine: "arr"}
	// An override means a file must be replaced, and the arrs do not do that
	// on request: their importer decides for itself whether a file is worth
	// taking. So an override always resolves to the plain move.
	useMove := strings.EqualFold(strings.TrimSpace(req.Engine), "move") || req.Override
	if req.Override && !strings.EqualFold(strings.TrimSpace(req.Engine), "move") {
		res.Warnings = append(res.Warnings,
			fmt.Sprintf("%s cannot be told to replace an existing file, so mediabridge moved it instead and asked %s to re-scan", arrTitle(preview.Arr), arrTitle(preview.Arr)))
	}
	if useMove {
		res.Engine = "move"
		if err := sortMoveFiles(preview, selected, req, &res); err != nil {
			return res, err
		}
		sortRescan(ctx, client, selected)
	} else {
		if err := sortArrImport(ctx, client, preview, selected, req, &res); err != nil {
			return res, err
		}
	}
	res.Summary = sortSummary(preview, selected, req)
	t.Invalidate()
	return res, nil
}

// sortArrImport hands the folder to the arr. Every selected file must be one
// the arr is willing to take: a partial import would leave the download torn
// between the library and the staging folder.
func sortArrImport(ctx context.Context, client *arrClient, preview SortPreview, selected []SortMatch, req SortApplyRequest, res *SortResult) error {
	var blocked []string
	for _, m := range selected {
		switch {
		case !m.Matched:
			blocked = append(blocked, fmt.Sprintf("%s is not in %s", m.Name, arrTitle(preview.Arr)))
		case m.Blocked:
			blocked = append(blocked, fmt.Sprintf("%s: %s", m.Name, m.BlockedReason()))
		case m.DestFolder == "":
			blocked = append(blocked, fmt.Sprintf("%s has no destination folder", m.Name))
		}
	}
	if len(blocked) > 0 {
		return fmt.Errorf("%s will not import this: %s", arrTitle(preview.Arr), strings.Join(blocked, "; "))
	}

	if req.IncludeSubtitle {
		if err := client.ensureExtraFiles(ctx); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("could not turn on %s's subtitle import (%v); the subtitle will stay in the download folder", arrTitle(preview.Arr), err))
		}
	}

	files := make([]map[string]any, 0, len(selected))
	for _, m := range selected {
		f := map[string]any{
			"path":         m.Path,
			"releaseGroup": m.ReleaseGroup,
		}
		if len(m.quality) > 0 && string(m.quality) != "null" {
			f["quality"] = m.quality
		}
		if len(m.languages) > 0 && string(m.languages) != "null" {
			f["languages"] = m.languages
		}
		if m.MediaType == "movie" {
			f["movieId"] = m.MovieID
		} else {
			f["seriesId"] = m.SeriesID
			f["episodeIds"] = m.EpisodeIDs
		}
		files = append(files, f)
	}

	mode := "move"
	if req.Copy {
		mode = "copy"
	}
	cmd, err := client.push(ctx, map[string]any{
		"name":       "ManualImport",
		"importMode": mode,
		"files":      files,
	})
	if err != nil {
		return err
	}
	res.CommandID = cmd.ID

	done, err := client.waitCommand(ctx, cmd.ID, 90*time.Second)
	if msg := strings.TrimSpace(done.Body.CompletionMessage); msg != "" {
		res.Summary = msg
	}
	if err != nil {
		return fmt.Errorf("%s started the import but it did not finish cleanly: %v", arrTitle(preview.Arr), err)
	}

	// Read the real paths back rather than predicting the arr's rename.
	imported := map[string]string{}
	for _, m := range selected {
		for _, p := range client.importedPaths(ctx, m.MovieID, m.SeriesID) {
			res.Moved = append(res.Moved, SortMove{From: m.Path, To: p})
			if _, seen := imported[m.Path]; !seen {
				imported[m.Path] = p
			}
		}
	}
	if req.IncludeSubtitle {
		sortAdoptSubtitles(preview, selected, req, imported, res)
	}
	return nil
}

// sortAdoptSubtitles carries over any subtitle the arr left behind.
//
// The arrs only bring extra files along when their own subtitle import is on,
// and turning that on changes nothing for an import that has already been
// planned -- so on a manual import the subtitle frequently stays put. That is
// invisible until the cleanup runs: the leftovers are deleted straight after an
// import, which would take the subtitle with them. The name here is built from
// the path the arr actually wrote, so the pair still matches.
func sortAdoptSubtitles(preview SortPreview, selected []SortMatch, req SortApplyRequest, imported map[string]string, res *SortResult) {
	for _, m := range selected {
		dst, ok := imported[m.Path]
		if !ok || strings.TrimSpace(dst) == "" {
			continue
		}
		for _, f := range preview.Files {
			if f.Kind != "subtitle" || !sortSubtitleBelongs(f.Name, m.Name) {
				continue
			}
			// Gone from the source means the arr did carry it across.
			if _, err := os.Stat(f.Path); err != nil {
				continue
			}
			target := strings.TrimSuffix(dst, filepath.Ext(dst)) + sortSubtitleSuffix(f.Name, m.Name) + filepath.Ext(f.Name)
			if _, err := os.Stat(target); err == nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s was left behind, and %s already exists", filepath.Base(f.Path), filepath.Base(target)))
				continue
			}
			if err := sortMoveFile(f.Path, target, req.Copy); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("the subtitle %s could not be moved: %v", filepath.Base(f.Path), err))
				continue
			}
			res.Moved = append(res.Moved, SortMove{From: f.Path, To: target})
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s did not import the subtitle, so mediabridge moved it in beside the video", arrTitle(preview.Arr)))
		}
	}
}

// sortSubtitleSuffix is what a subtitle adds after the video's stem: the
// language tag in "Film.en.srt", or nothing in "Film.srt". It is carried over
// so the pair keeps its language marker in the library.
func sortSubtitleSuffix(subName, videoName string) string {
	vs := strings.TrimSuffix(videoName, filepath.Ext(videoName))
	ss := strings.TrimSuffix(subName, filepath.Ext(subName))
	if len(vs) == 0 || len(ss) <= len(vs) || !strings.EqualFold(ss[:len(vs)], vs) {
		return ""
	}
	rest := ss[len(vs):]
	// Only a separator-led tag is carried. Anything else means the pairing is
	// looser than it looks, and gluing it on would build a nonsense file name.
	if rest[0] != '.' && rest[0] != '_' && rest[0] != '-' {
		return ""
	}
	return rest
}

// sortMoveFiles does the move itself, for downloads the arr will not take.
// Nothing is ever overwritten: if the arr's own name is already taken, the
// release keeps its own file name so a better copy is never destroyed.
func sortMoveFiles(preview SortPreview, selected []SortMatch, req SortApplyRequest, res *SortResult) error {
	var subtitles []SortFile
	if req.IncludeSubtitle {
		for _, f := range preview.Files {
			if f.Kind == "subtitle" {
				subtitles = append(subtitles, f)
			}
		}
	}

	for _, m := range selected {
		if strings.TrimSpace(m.DestFolder) == "" {
			return fmt.Errorf("%s: no destination folder could be worked out", m.Name)
		}
		if err := os.MkdirAll(m.DestFolder, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", m.DestFolder, err)
		}

		target := filepath.Join(m.DestFolder, m.FinalName)
		if existing, err := os.Stat(target); err == nil && !existing.IsDir() {
			if !req.Override {
				// Never destroy a file the user did not ask to replace: fall
				// back to the release's own name, which cannot collide.
				res.Warnings = append(res.Warnings,
					fmt.Sprintf("%s is already in %s, so the release kept its own name instead", filepath.Base(target), m.DestFolder))
				target = filepath.Join(m.DestFolder, m.Name)
			} else {
				if err := os.Remove(target); err != nil {
					return fmt.Errorf("replace %s: %w", filepath.Base(target), err)
				}
				res.Replaced = append(res.Replaced, target)
			}
		}
		if _, err := os.Stat(target); err == nil {
			return fmt.Errorf("%s already exists in %s", filepath.Base(target), m.DestFolder)
		}

		if err := sortMoveFile(m.Path, target, req.Copy); err != nil {
			return fmt.Errorf("move %s: %w", m.Name, err)
		}
		res.Moved = append(res.Moved, SortMove{From: m.Path, To: target})

		for _, s := range subtitles {
			if !sortSubtitleBelongs(s.Name, m.Name) {
				continue
			}
			subTarget := strings.TrimSuffix(target, filepath.Ext(target)) + filepath.Ext(s.Path)
			if _, err := os.Stat(subTarget); err == nil {
				if !req.Override {
					continue
				}
				if err := os.Remove(subTarget); err != nil {
					res.Warnings = append(res.Warnings, fmt.Sprintf("the subtitle %s was left alone: %v", filepath.Base(subTarget), err))
					continue
				}
				res.Replaced = append(res.Replaced, subTarget)
			}
			if err := sortMoveFile(s.Path, subTarget, req.Copy); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("the subtitle %s could not be moved: %v", s.Name, err))
				continue
			}
			res.Moved = append(res.Moved, SortMove{From: s.Path, To: subTarget})
		}
	}
	return nil
}

// sortSubtitleBelongs pairs a subtitle with a video by name, which is how
// releases are laid out: the subtitle's stem starts with the video's. An
// unambiguous pair is required, so a season pack keeps each subtitle with its
// own episode.
func sortSubtitleBelongs(subName, videoName string) bool {
	sv := strings.ToLower(strings.TrimSuffix(videoName, filepath.Ext(videoName)))
	ss := strings.ToLower(strings.TrimSuffix(subName, filepath.Ext(subName)))
	if len(sv) < 4 {
		return false
	}
	return strings.HasPrefix(ss, sv) || strings.HasPrefix(sv, ss)
}

func sortMoveFile(src, dst string, copyOnly bool) error {
	if copyOnly {
		return sortCopyFile(src, dst)
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// A rename across volumes fails; copy then drop the source.
	if err := sortCopyFile(src, dst); err != nil {
		return err
	}
	if err := os.Remove(src); err != nil {
		return err
	}
	return nil
}

func sortCopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// sortRescan asks the arr to look at the library again so a hand-moved file is
// noticed where a database write would normally have told it.
func sortRescan(ctx context.Context, client *arrClient, selected []SortMatch) {
	seen := map[string]bool{}
	for _, m := range selected {
		var body map[string]any
		var key string
		switch {
		case m.MovieID > 0:
			key = fmt.Sprintf("m%d", m.MovieID)
			body = map[string]any{"name": "RescanMovie", "movieId": m.MovieID}
		case m.SeriesID > 0:
			key = fmt.Sprintf("s%d", m.SeriesID)
			body = map[string]any{"name": "RescanSeries", "seriesId": m.SeriesID}
		default:
			continue
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		_, _ = client.push(ctx, body)
	}
}

func sortSummary(preview SortPreview, selected []SortMatch, req SortApplyRequest) string {
	verb := "Moved"
	if req.Copy {
		verb = "Copied"
	}
	replaced := ""
	if req.Override {
		replaced = ", replacing what was there"
	}
	if strings.EqualFold(req.Engine, "move") || req.Override {
		return fmt.Sprintf("%s %d file%s into the library%s", verb, len(selected), plural(len(selected)), replaced)
	}
	return fmt.Sprintf("%s imported %d file%s", arrTitle(preview.Arr), len(selected), plural(len(selected)))
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// put is the write half of the arr client; only the settings it touches need it.
func (a *arrClient) put(ctx context.Context, path string, body any, out any) error {
	buf, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, a.endpoint(path, nil), strings.NewReader(string(buf)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("%s %s: %s", a.name, path, resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
