// ttmgr searches for and installs tiptoi audio files.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/simonswine/ttmgr/gme"

	"github.com/mattn/go-isatty"
	"github.com/olekukonko/tablewriter"
	"github.com/urfave/cli/v3"
	"golang.org/x/net/html"
)

const api = "https://service.ravensburger.de/@api/deki/site/query"

var client = &http.Client{Timeout: 5 * time.Minute}

type result struct {
	Title   string `json:"title"`
	URI     string `json:"uri"`
	Content string `json:"content"`
}

func mounted(dir string) (bool, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return false, err
	}
	defer f.Close()
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false, err
	}
	s := bufio.NewScanner(f)
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) < 5 {
			continue
		}
		p := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(fields[4])
		if p == abs {
			return true, nil
		}
	}
	return false, s.Err()
}
func requireMount(dir string) error {
	ok, err := mounted(dir)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s is not a mount point; mount the tiptoi first", dir)
	}
	return nil
}
func get(raw string) (*http.Response, error) {
	resp, err := client.Get(raw)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", raw, resp.Status)
	}
	return resp, nil
}
func search(term string) ([]result, error) {
	u, _ := url.Parse(api)
	q := u.Query()
	q.Set("dream.out.format", "json")
	q.Set("sortBy", "-rank")
	q.Set("parser", "bestguess")
	q.Set("q", term)
	u.RawQuery = q.Encode()
	r, err := get(u.String())
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var data struct {
		Results []result `json:"result"`
	}
	if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
		return nil, err
	}
	var out []result
	for _, item := range data.Results {
		if strings.Contains(item.Content, "Audiodatei") && item.URI != "" {
			out = append(out, item)
		}
	}
	return out, nil
}
func downloadURL(page string) (string, error) {
	r, err := get(page)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	doc, err := html.Parse(r.Body)
	if err != nil {
		return "", err
	}
	var found string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if found != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			var class, href string
			for _, a := range n.Attr {
				if a.Key == "class" {
					class = a.Val
				}
				if a.Key == "href" {
					href = a.Val
				}
			}
			for _, c := range strings.Fields(class) {
				if c == "link-https" && strings.HasPrefix(href, "https://") {
					found = href
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	if found == "" {
		return "", errors.New("no download link found on product page")
	}
	return found, nil
}
func install(dir, raw string) error {
	if err := requireMount(dir); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	name := filepath.Base(u.Path)
	if name == "." || name == "/" || !strings.EqualFold(filepath.Ext(name), ".gme") {
		return fmt.Errorf("unexpected download filename %q", name)
	}
	dest := filepath.Join(dir, name)
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("%s already exists; refusing to overwrite", dest)
	} else if !os.IsNotExist(err) {
		return err
	}
	r, err := get(raw)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	// Download outside the device first, then copy to a temporary file on the device.
	tmp, err := os.CreateTemp("", "ttmgr-*.gme")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	fmt.Printf("Downloading %s...\n", name)
	if _, err = io.Copy(tmp, r.Body); err != nil {
		return err
	}
	if _, err = tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err = requireMount(dir); err != nil {
		return err
	}
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	success := false
	defer func() {
		out.Close()
		if !success {
			os.Remove(dest)
		}
	}()
	fmt.Printf("Copying to %s...\n", dest)
	if _, err = io.Copy(out, tmp); err != nil {
		return err
	}
	if err = out.Sync(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	success = true
	fmt.Println("Done. Safely eject the tiptoi before disconnecting.")
	return nil
}
func run() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	user := os.Getenv("USER")
	if user == "" {
		user = filepath.Base(home)
	}
	app := &cli.Command{
		Name: "ttmgr", Usage: "Manage tiptoi audio files",
		Flags: []cli.Flag{&cli.StringFlag{Name: "mount", Value: filepath.Join("/media", user, "tiptoi"), Usage: "tiptoi mount point"}},
		Commands: []*cli.Command{
			{Name: "status", Usage: "Show mount status", Action: func(ctx context.Context, cmd *cli.Command) error {
				dir := cmd.String("mount")
				ok, err := mounted(dir)
				if err != nil {
					return err
				}
				if ok {
					fmt.Printf("Mounted: %s\n", dir)
				} else {
					fmt.Printf("Not mounted: %s\n", dir)
				}
				return nil
			}},
			{Name: "list", Usage: "List audio files on the device", Action: func(ctx context.Context, cmd *cli.Command) error {
				dir := cmd.String("mount")
				if err := requireMount(dir); err != nil {
					return err
				}
				entries, err := os.ReadDir(dir)
				if err != nil {
					return err
				}
				table := tablewriter.NewTable(os.Stdout)
				table.Header("File", "Size", "Product ID")
				for _, e := range entries {
					if !e.IsDir() && !strings.HasPrefix(e.Name(), "._") && strings.EqualFold(filepath.Ext(e.Name()), ".gme") {
						info, err := e.Info()
						if err != nil {
							return err
						}
						id := "—"
						if header, err := gme.ReadFile(filepath.Join(dir, e.Name())); err != nil {
							fmt.Fprintf(os.Stderr, "warning: %s: %v\n", e.Name(), err)
						} else {
							id = strconv.FormatUint(uint64(header.ProductID), 10)
						}
						if err := table.Append(e.Name(), fmt.Sprintf("%.1f MiB", float64(info.Size())/(1024*1024)), id); err != nil {
							return err
						}
					}
				}
				return table.Render()
			}},
			{Name: "find", Usage: "Search and install an audio file", ArgsUsage: "SEARCH TERM", Action: func(ctx context.Context, cmd *cli.Command) error {
				dir := cmd.String("mount")
				if cmd.NArg() == 0 {
					return errors.New("find requires a search term")
				}
				if err := requireMount(dir); err != nil {
					return err
				}
				results, err := search(strings.Join(cmd.Args().Slice(), " "))
				if err != nil {
					return err
				}
				if len(results) == 0 {
					return errors.New("no audio files found")
				}
				table := tablewriter.NewTable(os.Stdout)
				table.Header("#", "Title")
				for i, r := range results {
					title := r.Title
					if isatty.IsTerminal(os.Stdout.Fd()) && strings.HasPrefix(r.URI, "https://") && !strings.ContainsAny(r.URI, "\x1b\a\r\n") {
						title = "\x1b]8;;" + r.URI + "\x1b\\" + title + "\x1b]8;;\x1b\\"
					}
					if err := table.Append(strconv.Itoa(i+1), title); err != nil {
						return err
					}
				}
				if err := table.Render(); err != nil {
					return err
				}
				fmt.Print("Select a number (or q to cancel): ")
				line, err := bufio.NewReader(os.Stdin).ReadString('\n')
				if err != nil && len(line) == 0 {
					return err
				}
				line = strings.TrimSpace(line)
				if strings.EqualFold(line, "q") {
					return nil
				}
				n, err := strconv.Atoi(line)
				if err != nil || n < 1 || n > len(results) {
					return errors.New("invalid selection")
				}
				link, err := downloadURL(results[n-1].URI)
				if err != nil {
					return err
				}
				return install(dir, link)
			}},
		},
	}
	return app.Run(context.Background(), os.Args)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "ttmgr:", err)
		os.Exit(1)
	}
}
