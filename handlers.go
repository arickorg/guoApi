package main

import (
	"errors"
	"strconv"
	"strings"

	"github.com/beilunyang/openhongguo/sdk"
	"github.com/beilunyang/openhongguo/sdk/model"
	"github.com/gin-gonic/gin"
)

var (
	discoverChannels = []string{
		"推荐", "recommend", "漫剧", "motion", "真人剧", "live", "找剧",
		"首页真人剧", "首页漫剧", "电影", "听书", "小说", "社区", "漫画",
		"大视听", "经典", "知识",
	}
	searchTabs    = []string{"短剧", "short", "综合", "剧集", "视频", "讨论", "小说", "用户", "听书"}
	searchFilters = []string{
		sdk.SearchFilterShortPlay, sdk.SearchFilterComic, sdk.SearchFilterAIComic,
		sdk.SearchFilterFilm, sdk.SearchFilterUnwatched,
	}
	shortFilterKeys = []string{
		"category_dim_epoch", "online_time", "gender", "category_dim_role",
		"genre", "creation_status", "sort", "category_dim_theme",
	}
	landingFilterKeys = []string{"book_status", "sort_by", "sub_category", "word_type"}
)

// pagerPage is what a /all endpoint returns: rows collected from up to
// `pages` SDK pager calls, with cross-page duplicates removed.
type pagerPage struct {
	Items   []model.SeriesSummary `json:"items"`
	HasMore bool                  `json:"has_more"`
	Pages   int                   `json:"pages"`
}

func (a *api) collectPager(c *gin.Context, pager *sdk.Pager, pages int) {
	items := make([]model.SeriesSummary, 0)
	more := true
	fetched := 0
	for fetched < pages && more {
		batch, next, err := pager.Next(c.Request.Context())
		if err != nil {
			a.fail(c, err)
			return
		}
		items = append(items, batch...)
		more = next
		fetched++
	}
	a.respond(c, pagerPage{Items: items, HasMore: more, Pages: fetched})
}

func (a *api) discover(c *gin.Context) {
	channel := strings.TrimSpace(c.Query("channel"))
	if channel != "" && !a.enumQuery(c, "channel", channel, discoverChannels...) {
		return
	}
	page, err := a.client.Discover(c.Request.Context(), sdk.DiscoverOptions{
		Channel: channel,
		Cursor:  c.Query("cursor"),
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

func (a *api) discoverAll(c *gin.Context) {
	channel := strings.TrimSpace(c.Query("channel"))
	if channel != "" && !a.enumQuery(c, "channel", channel, discoverChannels...) {
		return
	}
	pages, ok := a.intQuery(c, "pages", defaultPagerPages, 1, maxPagerPages)
	if !ok {
		return
	}
	pager := a.client.DiscoverPager(sdk.DiscoverOptions{
		Channel: channel,
		Cursor:  c.Query("cursor"),
	})
	a.collectPager(c, pager, pages)
}

func (a *api) search(c *gin.Context) {
	query, ok := a.requiredQuery(c, "q")
	if !ok {
		return
	}
	tab := strings.TrimSpace(c.Query("tab"))
	if tab != "" && !a.enumQuery(c, "tab", tab, searchTabs...) {
		return
	}
	pageSize, ok := a.intQuery(c, "page_size", 0, 0, maxPageSize)
	if !ok {
		return
	}
	filters, ok := a.searchFilters(c, tab)
	if !ok {
		return
	}
	page, err := a.client.Search(c.Request.Context(), query, sdk.SearchOptions{
		Cursor:   c.Query("cursor"),
		PageSize: pageSize,
		Tab:      tab,
		Filters:  filters,
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

func (a *api) searchAll(c *gin.Context) {
	query, ok := a.requiredQuery(c, "q")
	if !ok {
		return
	}
	tab := strings.TrimSpace(c.Query("tab"))
	if tab != "" && !a.enumQuery(c, "tab", tab, searchTabs...) {
		return
	}
	pageSize, ok := a.intQuery(c, "page_size", 0, 0, maxPageSize)
	if !ok {
		return
	}
	filters, ok := a.searchFilters(c, tab)
	if !ok {
		return
	}
	pages, ok := a.intQuery(c, "pages", defaultPagerPages, 1, maxPagerPages)
	if !ok {
		return
	}
	pager := a.client.SearchPager(query, sdk.SearchOptions{
		Cursor:   c.Query("cursor"),
		PageSize: pageSize,
		Tab:      tab,
		Filters:  filters,
	})
	a.collectPager(c, pager, pages)
}

func (a *api) searchFilters(c *gin.Context, tab string) ([]string, bool) {
	filters := c.QueryArray("filter")
	if len(filters) == 0 {
		return nil, true
	}
	if tab != "" && tab != "短剧" && tab != "short" && tab != "综合" {
		a.badRequest(c, "filter applies to the 综合 tab only")
		return nil, false
	}
	for _, f := range filters {
		if !contains(searchFilters, f) {
			a.badRequest(c, "unknown filter "+strconv.Quote(f))
			return nil, false
		}
	}
	return filters, true
}

func (a *api) suggest(c *gin.Context) {
	prefix, ok := a.requiredQuery(c, "prefix")
	if !ok {
		return
	}
	suggestions, err := a.client.Suggest(c.Request.Context(), prefix)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, suggestions)
}

func (a *api) hotSearch(c *gin.Context) {
	hot, err := a.client.HotSearch(c.Request.Context())
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, hot)
}

func (a *api) searchCues(c *gin.Context) {
	cues, err := a.client.SearchCues(c.Request.Context())
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, cues)
}

func (a *api) newReleases(c *gin.Context) {
	date := strings.TrimSpace(c.Query("date"))
	if date != "" && !validDate(date) {
		a.badRequest(c, "date must be YYYYMMDD")
		return
	}
	page, err := a.client.NewReleases(c.Request.Context(), sdk.NewReleaseQuery{
		Date:   date,
		Cursor: c.Query("cursor"),
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

const maxBatchIDs = 100

func (a *api) getSeriesBatch(c *gin.Context) {
	raw := strings.TrimSpace(c.Query("ids"))
	if raw == "" {
		a.badRequest(c, "missing ids")
		return
	}
	parts := strings.Split(raw, ",")
	ids := make([]string, 0, len(parts))
	for _, part := range parts {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if !validID(id) {
			a.badRequest(c, "ids must be comma-separated 4-25 digit IDs")
			return
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		a.badRequest(c, "missing ids")
		return
	}
	if len(ids) > maxBatchIDs {
		a.badRequest(c, "at most "+strconv.Itoa(maxBatchIDs)+" ids per request")
		return
	}
	details, err := a.client.GetSeriesBatch(c.Request.Context(), ids)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, details)
}

func (a *api) getSeries(c *gin.Context) {
	id, ok := a.pathID(c, "series_id")
	if !ok {
		return
	}
	series, err := a.client.GetSeries(c.Request.Context(), id)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, series)
}

func (a *api) listEpisodes(c *gin.Context) {
	id, ok := a.pathID(c, "series_id")
	if !ok {
		return
	}
	pageSize, ok := a.intQuery(c, "page_size", 0, 0, maxPageSize)
	if !ok {
		return
	}
	page, err := a.client.ListEpisodes(c.Request.Context(), id, sdk.EpisodeOptions{
		Cursor:   c.Query("cursor"),
		PageSize: pageSize,
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

func (a *api) listDanmaku(c *gin.Context) {
	seriesID, ok := a.pathID(c, "series_id")
	if !ok {
		return
	}
	episodeID, ok := a.queryID(c, "episode_id")
	if !ok {
		return
	}
	cursor := c.Query("cursor")
	var startMS int64
	if raw := strings.TrimSpace(c.Query("start_ms")); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			a.badRequest(c, "start_ms must be a non-negative integer")
			return
		}
		startMS = n
	}
	if cursor != "" && startMS != 0 {
		a.badRequest(c, "pass cursor or start_ms, not both")
		return
	}
	pageSize, ok := a.intQuery(c, "page_size", 0, 0, maxPageSize)
	if !ok {
		return
	}
	page, err := a.client.ListDanmaku(c.Request.Context(), seriesID, episodeID, sdk.DanmakuOptions{
		Cursor:   cursor,
		StartMs:  startMS,
		PageSize: pageSize,
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

func (a *api) seasons(c *gin.Context) {
	id, ok := a.pathID(c, "series_id")
	if !ok {
		return
	}
	album, err := a.client.Seasons(c.Request.Context(), id)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, album)
}

func (a *api) seriesRecommend(c *gin.Context) {
	id, ok := a.pathID(c, "series_id")
	if !ok {
		return
	}
	recommend, err := a.client.SeriesRecommend(c.Request.Context(), id)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, recommend)
}

func (a *api) getAlbum(c *gin.Context) {
	id, ok := a.pathID(c, "album_id")
	if !ok {
		return
	}
	album, err := a.client.GetAlbum(c.Request.Context(), id, sdk.AlbumOptions{})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, album)
}

func (a *api) shortRank(c *gin.Context) {
	ranking, err := a.client.ShortRank(c.Request.Context(), sdk.ShortRankQuery{
		Content: strings.TrimSpace(c.Query("content")),
		Board:   strings.TrimSpace(c.Query("board")),
		Cursor:  c.Query("cursor"),
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, ranking)
}

func (a *api) shortFilterPanel(c *gin.Context) {
	genre := strings.TrimSpace(c.Query("genre"))
	if genre != "" && !a.enumQuery(c, "genre", genre, "short_play", "comic_series", "ai_series") {
		return
	}
	rows, err := a.client.ShortFilterPanel(c.Request.Context(), genre)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, rows)
}

func (a *api) shortFilter(c *gin.Context) {
	selections, err := parsePairs(c.QueryArray("selection"))
	if err != nil {
		a.badRequest(c, "selection: "+err.Error())
		return
	}
	for key := range selections {
		if !contains(shortFilterKeys, key) {
			a.badRequest(c, "unknown selection row "+strconv.Quote(key))
			return
		}
	}
	page, err := a.client.ShortFilter(c.Request.Context(), sdk.ShortFilterQuery{
		Selections: selections,
		Cursor:     c.Query("cursor"),
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

func (a *api) rankRows(c *gin.Context) {
	offset, ok := a.intQuery(c, "offset", 0, 0, 1_000_000)
	if !ok {
		return
	}
	ranking, err := a.client.RankRows(c.Request.Context(), strings.TrimSpace(c.Query("cell_id")), offset)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, ranking)
}

func (a *api) rankGroups(c *gin.Context) {
	groups, err := a.client.RankGroups(c.Request.Context())
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, groups)
}

func (a *api) ranking(c *gin.Context) {
	ranking, err := a.client.Ranking(
		c.Request.Context(),
		strings.TrimSpace(c.Query("activity_id")),
		strings.TrimSpace(c.Query("rank_list_id")),
	)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, ranking)
}

func (a *api) categories(c *gin.Context) {
	categoryID := strings.TrimSpace(c.Param("category_id"))
	if categoryID == "" {
		a.badRequest(c, "missing category_id")
		return
	}
	page, err := a.client.Categories(c.Request.Context(), categoryID)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

func (a *api) categoryLanding(c *gin.Context) {
	categoryID := strings.TrimSpace(c.Param("category_id"))
	if categoryID == "" {
		a.badRequest(c, "missing category_id")
		return
	}
	tab := strings.TrimSpace(c.Query("tab"))
	if tab != "" && !a.enumQuery(c, "tab", tab, "8", "1", "0") {
		return
	}
	filters, err := parsePairs(c.QueryArray("filter"))
	if err != nil {
		a.badRequest(c, "filter: "+err.Error())
		return
	}
	for key, values := range filters {
		if !contains(landingFilterKeys, key) {
			a.badRequest(c, "unknown filter group "+strconv.Quote(key))
			return
		}
		if len(values) > 1 {
			a.badRequest(c, "filter group "+strconv.Quote(key)+" takes one value")
			return
		}
	}
	page, err := a.client.CategoryLanding(c.Request.Context(), categoryID, sdk.LandingOptions{
		Tab:     tab,
		Filters: firstValues(filters),
		Cursor:  c.Query("cursor"),
	})
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

func (a *api) person(c *gin.Context) {
	id, ok := a.pathID(c, "user_id")
	if !ok {
		return
	}
	person, err := a.client.Person(c.Request.Context(), id)
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, person)
}

func (a *api) personWorks(c *gin.Context) {
	id, ok := a.pathID(c, "user_id")
	if !ok {
		return
	}
	page, err := a.client.PersonWorks(c.Request.Context(), id, c.Query("cursor"))
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, page)
}

type playbackResult struct {
	Playback        *model.Playback   `json:"playback"`
	ContentKey      *model.ContentKey `json:"content_key,omitempty"`
	ContentKeyError *apiError         `json:"content_key_error,omitempty"`
}

func (a *api) resolvePlayback(c *gin.Context) {
	id, ok := a.pathID(c, "episode_id")
	if !ok {
		return
	}
	playback, err := a.client.ResolvePlayback(c.Request.Context(), id, sdk.PlaybackOptions{})
	if errors.Is(err, sdk.ErrDRMProtected) && playback != nil {
		key, keyErr := sdk.ContentKey(playback)
		if keyErr != nil {
			payload := errorPayload(keyErr)
			a.respond(c, playbackResult{Playback: playback, ContentKeyError: &payload})
			return
		}
		a.respond(c, playbackResult{Playback: playback, ContentKey: &key})
		return
	}
	if err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, playbackResult{Playback: playback})
}

func (a *api) resetDevice(c *gin.Context) {
	if err := a.client.ResetDevice(c.Request.Context()); err != nil {
		a.fail(c, err)
		return
	}
	a.respond(c, gin.H{"reset": true})
}
