package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Repositório oficial do ZTube: é daqui, e só daqui, que vêm as versões novas.
const repoApp = "RosaniFerreira/Ztube"

type RelNote struct {
	Tag  string `json:"tag"`
	Date string `json:"date"`
	Body string `json:"body"`
}

type appRel struct {
	Tag       string    `json:"tag_name"`
	Body      string    `json:"body"`
	Published string    `json:"published_at"`
	Draft     bool      `json:"draft"`
	Pre       bool      `json:"prerelease"`
	Assets    []ghAsset `json:"assets"`
}

var appRels []appRel

// "v1.10.0" > "v1.9.2"
func verParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	var out []int
	for _, p := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(strings.TrimFunc(p, func(r rune) bool { return r < '0' || r > '9' }))
		out = append(out, n)
	}
	return out
}

func verNewer(a, b string) bool {
	pa, pb := verParts(a), verParts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func fetchAppReleases() {
	resp, err := ghGet("https://api.github.com/repos/" + repoApp + "/releases?per_page=20")
	if err != nil {
		return
	}
	defer resp.Body.Close()
	var rels []appRel
	if json.NewDecoder(resp.Body).Decode(&rels) == nil {
		toolsMu.Lock()
		appRels = rels
		toolsMu.Unlock()
	}
}

// Versões publicadas mais novas que esta, da mais nova para a mais antiga.
func newerApp() []appRel {
	toolsMu.Lock()
	defer toolsMu.Unlock()
	var out []appRel
	for _, r := range appRels {
		if !r.Draft && !r.Pre && verNewer(r.Tag, appVersion) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return verNewer(out[i].Tag, out[j].Tag) })
	return out
}

func appTool() Tool {
	t := Tool{ID: "app", Status: "ok", Version: appVersion, Latest: appVersion, Source: "ztube"}
	if nr := newerApp(); len(nr) > 0 {
		t.Status = "old"
		t.Latest = strings.TrimPrefix(nr[0].Tag, "v")
		for _, r := range nr {
			t.Notes = append(t.Notes, RelNote{Tag: r.Tag, Date: r.Published, Body: r.Body})
		}
		if a := (&ghRel{Assets: nr[0].Assets}).asset("ZTube.exe"); a != nil {
			t.Size = mb(a.Size)
		}
	}
	return t
}

// Baixa a versão nova, confere, troca o executável e reabre o app.
func installApp() error {
	nr := newerApp()
	if len(nr) == 0 {
		fetchAppReleases()
		if nr = newerApp(); len(nr) == 0 {
			return errors.New("Você já está na versão mais recente do ZTube.")
		}
	}
	rel := &ghRel{Tag: nr[0].Tag, Assets: nr[0].Assets}
	a := rel.asset("ZTube.exe")
	if a == nil {
		return errors.New("A versão nova ainda não tem o ZTube.exe publicado. Tente de novo em alguns minutos.")
	}
	tmp, err := downloadVerified(rel, a, "app", "ZTube "+strings.TrimPrefix(rel.Tag, "v"), 0, 1)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	setBusy("app", 97, "Instalando a versão nova…")
	exe, err := os.Executable()
	if err != nil {
		return errors.New("Não consegui encontrar o ZTube no computador.")
	}
	exe, _ = filepath.EvalSymlinks(exe)
	novo, velho := exe+".novo", exe+".antigo"
	if err := copyFile(tmp, novo); err != nil {
		return errors.New("Não consegui gravar na pasta do ZTube. Se ele estiver numa pasta protegida, baixe a versão nova pela página do GitHub.")
	}
	_ = os.Remove(velho)
	// O Windows deixa renomear um programa aberto, mas não apagar.
	if err := os.Rename(exe, velho); err != nil {
		os.Remove(novo)
		return errors.New("Não consegui substituir o ZTube. Baixe a versão nova pela página do GitHub.")
	}
	if err := os.Rename(novo, exe); err != nil {
		_ = os.Rename(velho, exe)
		return errors.New("Não consegui instalar a versão nova. O ZTube continua na versão atual.")
	}
	setBusy("app", 100, "Reabrindo o ZTube…")
	go func() {
		time.Sleep(600 * time.Millisecond)
		stopAll()
		cmd := exec.Command(exe, "--atualizado")
		_ = cmd.Start()
		w.Dispatch(func() { w.Terminate() })
	}()
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}

// Ao abrir, apaga a cópia antiga que sobrou da última atualização.
func cleanOldExe() {
	if exe, err := os.Executable(); err == nil {
		go func() {
			for i := 0; i < 10; i++ {
				if os.Remove(exe+".antigo") == nil || !fileExists(exe+".antigo") {
					return
				}
				time.Sleep(time.Second)
			}
		}()
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }
