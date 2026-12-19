// Command nirsoft-sync fetches official NirSoft PAD XML metadata and updates
// version numbers and download links inside internal/nirsoft/catalog.json
// without ever embedding any executable binaries.
package main

import (
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"arca/internal/model"
)

type padXML struct {
	ProgramInfo struct {
		ProgramName    string `xml:"Program_Name"`
		ProgramVersion string `xml:"Program_Version"`
	} `xml:"Program_Info"`
	WebInfo struct {
		DownloadURLs struct {
			PrimaryDownloadURL string `xml:"Primary_Download_URL"`
		} `xml:"Download_URLs"`
	} `xml:"Web_Info"`
}

func main() {
	catalogPath := flag.String("catalog", "internal/nirsoft/catalog.json", "path to catalog.json")
	flag.Parse()

	raw, err := os.ReadFile(*catalogPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read catalog: %v\n", err)
		os.Exit(1)
	}
	var tools []model.NirSoftTool
	if err := json.Unmarshal(raw, &tools); err != nil {
		fmt.Fprintf(os.Stderr, "parse catalog: %v\n", err)
		os.Exit(1)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	updated := 0
	for i := range tools {
		padURL := strings.Replace(tools[i].HomeURL, ".html", ".xml", 1)
		if !strings.HasSuffix(padURL, ".xml") {
			continue
		}
		ver, dl := fetchPAD(client, padURL)
		if ver != "" && ver != tools[i].Version {
			fmt.Printf("%s: %s -> %s\n", tools[i].Slug, tools[i].Version, ver)
			tools[i].Version = ver
			updated++
		}
		if dl != "" && strings.HasPrefix(dl, "https://www.nirsoft.net/") && tools[i].URL32 == "" {
			tools[i].URL32 = dl
		}
	}

	out, err := json.MarshalIndent(tools, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal catalog: %v\n", err)
		os.Exit(1)
	}
	out = append(out, '\n')
	if err := os.WriteFile(*catalogPath, out, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write catalog: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("synced %d tools (%d version updates)\n", len(tools), updated)
}

func fetchPAD(client *http.Client, padURL string) (version, downloadURL string) {
	req, err := http.NewRequest(http.MethodGet, padURL, nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("User-Agent", "Arca-NirSoft-Sync/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return "", ""
	}
	var p padXML
	if err := xml.Unmarshal(data, &p); err != nil {
		return "", ""
	}
	return strings.TrimSpace(p.ProgramInfo.ProgramVersion), strings.TrimSpace(p.WebInfo.DownloadURLs.PrimaryDownloadURL)
}

