package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Seg struct {
	A    float64 `json:"a"`
	B    float64 `json:"b"` // 0 = até o fim
	Name string  `json:"name"`
	S    bool    `json:"s"`
}

type Info struct {
	Token     int     `json:"token"`
	URL       string  `json:"url"`
	Kind      string  `json:"kind"` // video, live, canal, playlist, mix
	Plat      string  `json:"plat"` // youtube, twitch, kick
	Sub       string  `json:"sub"`  // vod, clip (Twitch e Kick)
	Title     string  `json:"title"`
	Uploader  string  `json:"uploader"`
	ChannelURL string `json:"channelUrl"`
	Thumb     string  `json:"thumb"`
	Duration  float64 `json:"duration"`
	Count     int     `json:"count"`
	IsLive    bool    `json:"isLive"`
	WasLive   bool    `json:"wasLive"`  // live que já terminou (baixa como vídeo)
	PostLive  bool    `json:"postLive"` // terminou agora e o YouTube ainda está processando
	LiveSince int64   `json:"liveSince"`
	Chapters  []Seg   `json:"chapters"`
	DescSegs  []Seg   `json:"descSegs"`
	Err       string  `json:"err"`
	ErrKind   string  `json:"errKind"` // bot, idade, restrito
}

var (
	reChannel  = regexp.MustCompile(`(?i)youtube\.com/(@[^/?#]+|channel/[^/?#]+|c/[^/?#]+|user/[^/?#]+)(/[a-z]+)?/?(\?.*)?$`)
	rePlaylist = regexp.MustCompile(`(?i)youtube\.com/playlist\?`)
	reHasList  = regexp.MustCompile(`[?&]list=`)
	reLive     = regexp.MustCompile(`(?i)youtube\.com/live/`)
)

var (
	reTwitch      = regexp.MustCompile(`(?i)^https?://(?:www\.|m\.)?twitch\.tv/`)
	reTwitchClip  = regexp.MustCompile(`(?i)(clips\.twitch\.tv/|twitch\.tv/[^/]+/clip/)`)
	reTwitchVOD   = regexp.MustCompile(`(?i)twitch\.tv/(?:[^/]+/)?videos?/\d+`)
	reTwitchVideos = regexp.MustCompile(`(?i)twitch\.tv/[^/?#]+/videos/?(\?.*)?$`)
	reKick        = regexp.MustCompile(`(?i)^https?://(?:www\.)?kick\.com/`)
	reKickClip    = regexp.MustCompile(`(?i)kick\.com/[^/]+/clips/|[?&]clip=`)
	reKickVOD     = regexp.MustCompile(`(?i)kick\.com/(?:video/|[^/]+/videos/)`)
)

// Classifica o link na hora, antes mesmo de consultar o site.
func classify(url string) (kind, norm, plat, sub string) {
	u := strings.TrimSpace(url)
	switch {
	case reTwitch.MatchString(u) || strings.Contains(strings.ToLower(u), "clips.twitch.tv/"):
		switch {
		case reTwitchClip.MatchString(u):
			return "video", u, "twitch", "clip"
		case reTwitchVOD.MatchString(u):
			return "video", u, "twitch", "vod"
		case reTwitchVideos.MatchString(u):
			return "canal", u, "twitch", ""
		}
		return "live", u, "twitch", ""
	case reKick.MatchString(u):
		switch {
		case reKickClip.MatchString(u):
			return "video", u, "kick", "clip"
		case reKickVOD.MatchString(u):
			return "video", u, "kick", "vod"
		}
		return "live", u, "kick", ""
	case reChannel.MatchString(u) && !strings.Contains(u, "/watch"):
		m := reChannel.FindStringSubmatch(u)
		if m[2] == "" { // sem aba: usa a de vídeos
			base := strings.TrimRight(strings.SplitN(u, "?", 2)[0], "/")
			return "canal", base + "/videos", "youtube", ""
		}
		return "canal", u, "youtube", ""
	case rePlaylist.MatchString(u):
		return "playlist", u, "youtube", ""
	case reLive.MatchString(u):
		return "live", u, "youtube", ""
	case reHasList.MatchString(u):
		return "mix", u, "youtube", ""
	}
	return "video", u, "youtube", ""
}

func ytdlpEnv() []string {
	env := os.Environ()
	path := toolsDir
	for i, e := range env {
		if strings.HasPrefix(strings.ToUpper(e), "PATH=") {
			env[i] = "PATH=" + path + ";" + e[5:]
			path = ""
		}
	}
	if path != "" {
		env = append(env, "PATH="+path)
	}
	return append(env, "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
}

func ytdlpJSON(timeout time.Duration, args ...string) (map[string]any, error) {
	yp := ytdlpPath()
	if yp == "" {
		return nil, errors.New("tools")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	base := []string{"-J", "--no-warnings", "--encoding", "utf-8"}
	if fp := ffmpegPath(); fp != "" {
		base = append(base, "--ffmpeg-location", fp)
	}
	cmd := exec.CommandContext(ctx, yp, append(base, args...)...)
	cmd.Env = ytdlpEnv()
	hideWindow(cmd)
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		msg := errb.String()
		if i := strings.LastIndex(msg, "ERROR:"); i >= 0 {
			msg = strings.TrimSpace(msg[i+6:])
		}
		if ctx.Err() != nil {
			msg = "timeout"
		}
		return nil, errors.New(firstLine(msg))
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		return nil, errors.New("resposta inválida")
	}
	return m, nil
}

func str(m map[string]any, k string) string {
	if v, ok := m[k].(string); ok {
		return v
	}
	return ""
}

func num(m map[string]any, k string) float64 {
	switch v := m[k].(type) {
	case float64:
		return v
	case string:
		f, _ := strconv.ParseFloat(v, 64)
		return f
	}
	return 0
}

func bestThumb(m map[string]any, preferAvatar bool) string {
	ths, _ := m["thumbnails"].([]any)
	if preferAvatar {
		for _, t := range ths {
			tm, _ := t.(map[string]any)
			if strings.Contains(str(tm, "id"), "avatar") {
				return str(tm, "url")
			}
		}
	}
	if s := str(m, "thumbnail"); s != "" {
		return s
	}
	// a de maior resolução que não seja gigante
	best, bw := "", 0.0
	for _, t := range ths {
		tm, _ := t.(map[string]any)
		w := num(tm, "width")
		if u := str(tm, "url"); u != "" && (best == "" || (w > bw && w <= 1280)) {
			best, bw = u, w
		}
	}
	return best
}

const (
	msgBot      = "O YouTube pediu para confirmar que você não é um robô. Espere alguns minutos e tente de novo; se continuar, desligue a VPN ou troque de rede."
	msgIdade    = "Esse vídeo tem restrição de idade e o YouTube exige login. O ZTube não entra em contas, então não consegue baixar."
	msgMembros  = "Esse vídeo é só para membros ou inscritos. O ZTube não entra em contas, então não consegue baixar."
	msgPrivado  = "Esse vídeo é privado. O ZTube não entra em contas, então não consegue baixar."
)

const msgUpdate = "O site mudou alguma coisa e o yt-dlp ainda não acompanhou. Atualize o yt-dlp em Requisitos e tente de novo."

// Classifica os erros para mostrar o aviso certo:
// bot, idade e restrito pedem login (o ZTube não entra em contas);
// update é quando o site mudou e atualizar o yt-dlp costuma resolver.
func loginKind(e string) (kind, msg string) {
	l := strings.ToLower(e)
	switch {
	case strings.Contains(l, "not a bot"):
		return "bot", msgBot
	case strings.Contains(l, "confirm your age") || strings.Contains(l, "age-restricted") || strings.Contains(l, "inappropriate for some users") || strings.Contains(l, "age restricted"):
		return "idade", msgIdade
	case strings.Contains(l, "members") || strings.Contains(l, "join this channel") || strings.Contains(l, "subscriber") || strings.Contains(l, "sub-only") || strings.Contains(l, "subscribers-only") || strings.Contains(l, "subscription"):
		return "restrito", msgMembros
	case strings.Contains(l, "private video") || strings.Contains(l, "is private"):
		return "restrito", msgPrivado
	case strings.Contains(l, "twitch") && strings.Contains(l, "403"):
		// Na Twitch, VOD que só abre para inscritos responde "acesso negado" (403).
		return "restrito", "Esse VOD não abriu sem login. Ele provavelmente é só para inscritos, e o ZTube não entra em contas."
	case strings.Contains(l, "requires authentication") || strings.Contains(l, "login required") || strings.Contains(l, "--cookies") || strings.Contains(l, "account cookies"):
		return "restrito", "Esse conteúdo só abre com login. O ZTube não entra em contas, então não consegue baixar."
	case strings.Contains(l, "http error 403") || strings.Contains(l, "nsig") || strings.Contains(l, "signature") || strings.Contains(l, "requested format is not available") ||
		strings.Contains(l, "unable to extract") || strings.Contains(l, "unable to download json metadata") || strings.Contains(l, "please report this issue") || strings.Contains(l, "update to the latest version") || strings.Contains(l, "http error 404"):
		return "update", msgUpdate
	}
	return "", ""
}

func friendlyProbeErr(e string) string {
	if _, m := loginKind(e); m != "" {
		return m
	}
	switch {
	case e == "tools":
		return "tools"
	case strings.Contains(e, "not currently live") || strings.Contains(e, "is offline") || strings.Contains(e, "is not live"):
		return "Esse canal não está ao vivo agora. Para baixar uma live que já acabou, cole o link do VOD."
	case e == "timeout":
		return "O site demorou demais para responder. Tente de novo."
	case strings.Contains(e, "unavailable") || strings.Contains(e, "not available"):
		return "Esse vídeo não está disponível."
	case strings.Contains(e, "Unsupported URL") || strings.Contains(e, "is not a valid URL"):
		return "Esse link não foi reconhecido."
	}
	return "Não consegui ler esse link. Confira se ele está completo."
}

func probe(token int, url string) Info {
	kind, norm, plat, sub := classify(url)
	info := Info{Token: token, URL: norm, Kind: kind, Plat: plat, Sub: sub}
	var m map[string]any
	var err error
	switch kind {
	case "canal", "playlist":
		m, err = ytdlpJSON(3*time.Minute, "--flat-playlist", "--yes-playlist", norm)
	default:
		m, err = ytdlpJSON(90*time.Second, "--no-playlist", "--skip-download", norm)
	}
	if err != nil {
		info.ErrKind, _ = loginKind(err.Error())
		info.Err = friendlyProbeErr(err.Error())
		return info
	}
	info.Title = str(m, "title")
	info.Uploader = str(m, "uploader")
	if info.Uploader == "" {
		info.Uploader = str(m, "channel")
	}
	info.Duration = num(m, "duration")
	info.ChannelURL = str(m, "channel_url")
	if info.ChannelURL == "" {
		info.ChannelURL = str(m, "uploader_url")
	}
	if kind == "canal" || kind == "playlist" {
		entries, _ := m["entries"].([]any)
		info.Count = int(num(m, "playlist_count"))
		if info.Count == 0 {
			info.Count = len(entries)
		}
		info.Thumb = bestThumb(m, kind == "canal")
		if info.Thumb == "" && len(entries) > 0 {
			if e, ok := entries[0].(map[string]any); ok {
				info.Thumb = bestThumb(e, false)
			}
		}
		if kind == "canal" {
			t := info.Uploader
			if t == "" {
				t = strings.TrimSuffix(info.Title, " - Videos")
			}
			info.Title = t
			if h := str(m, "uploader_id"); h != "" {
				info.Uploader = h
			}
		}
		return info
	}
	info.Thumb = bestThumb(m, false)
	switch ls := str(m, "live_status"); {
	case ls == "is_live" || m["is_live"] == true || ls == "post_live":
		info.IsLive = ls != "post_live"
		info.PostLive = ls == "post_live"
		info.Kind = "live"
		info.LiveSince = int64(num(m, "release_timestamp"))
		if info.LiveSince == 0 {
			info.LiveSince = int64(num(m, "timestamp"))
		}
	case ls == "is_upcoming":
		info.Err = "Essa live ainda não começou. Cole o link de novo quando ela estiver no ar."
		return info
	default:
		// Live encerrada (ou link /live/ de algo que não está no ar): é um vídeo comum.
		info.WasLive = ls == "was_live"
		if info.Kind == "live" {
			info.Kind = "video"
		}
	}
	if chs, ok := m["chapters"].([]any); ok {
		for _, c := range chs {
			cm, _ := c.(map[string]any)
			info.Chapters = append(info.Chapters, Seg{A: num(cm, "start_time"), B: num(cm, "end_time"), Name: str(cm, "title"), S: true})
		}
	}
	info.DescSegs = parseStamps(str(m, "description"), info.Duration)
	return info
}

// ---------- tempos escritos em texto ----------

var (
	reStampStart = regexp.MustCompile(`^\s*(?:[-–•*·▶►]\s*)?[\(\[]?((?:\d{1,2}:)?\d{1,2}:\d{2})[\)\]]?\s*(?:[-–—:|.]\s*)?(.*)$`)
	reStampEnd   = regexp.MustCompile(`^\s*(?:[-–•*·▶►]\s*)?(.+?)\s*[-–—:|]?\s*[\(\[]?((?:\d{1,2}:)?\d{1,2}:\d{2})[\)\]]?\s*$`)
)

func parseClock(s string) float64 {
	parts := strings.Split(s, ":")
	t := 0.0
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return -1
		}
		t = t*60 + float64(n)
	}
	return t
}

// Lê listas como "0:12 Moeda" ou "Moeda - 0:12" e transforma em fatias.
func parseStamps(text string, dur float64) []Seg {
	type st struct {
		t    float64
		name string
	}
	var list []st
	seen := map[float64]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || len(line) > 200 {
			continue
		}
		var t float64 = -1
		var name string
		if m := reStampStart.FindStringSubmatch(line); m != nil {
			t, name = parseClock(m[1]), m[2]
		} else if m := reStampEnd.FindStringSubmatch(line); m != nil {
			t, name = parseClock(m[2]), m[1]
		}
		if t < 0 || seen[t] || (dur > 0 && t >= dur) {
			continue
		}
		seen[t] = true
		list = append(list, st{t, strings.Trim(strings.TrimSpace(name), "-–—:| ")})
	}
	if len(list) < 2 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].t < list[j].t })
	var segs []Seg
	for i, s := range list {
		b := dur
		if i+1 < len(list) {
			b = list[i+1].t
		}
		name := s.name
		if name == "" {
			name = "Parte " + strconv.Itoa(i+1)
		}
		segs = append(segs, Seg{A: s.t, B: b, Name: name, S: true})
	}
	return segs
}

// Procura tempos no comentário fixado (ou num comentário do próprio canal).
func pinnedSegs(url string, dur float64) ([]Seg, error) {
	m, err := ytdlpJSON(2*time.Minute, "--no-playlist", "--skip-download", "--write-comments",
		"--extractor-args", "youtube:max_comments=40,all,0,0;comment_sort=top", url)
	if err != nil {
		return nil, err
	}
	cs, _ := m["comments"].([]any)
	var fallback []Seg
	for _, c := range cs {
		cm, _ := c.(map[string]any)
		segs := parseStamps(str(cm, "text"), dur)
		if len(segs) < 2 {
			continue
		}
		if cm["is_pinned"] == true {
			return segs, nil
		}
		if cm["author_is_uploader"] == true && fallback == nil {
			fallback = segs
		}
	}
	return fallback, nil
}
