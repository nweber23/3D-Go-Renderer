// Command fetchmodels downloads the large sample scans, which are kept out of
// the working tree to keep checkouts small.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

// baseURL pins the last commit that held the files, so their content is fixed.
const baseURL = "https://raw.githubusercontent.com/nweber23/3D-Go-Renderer/dc2083e46867b2be96f26510badff71710c6f322/models/"

type asset struct{ name, sha256 string }

var assets = []asset{
	{"PortaNigra-from-vertex.mtl", "8ed425e8cd80aa3cb91673a81abd9ace7fead4523f8590668c9203c261a20110"},
	{"PortaNigra-from-vertex.obj", "54eb41a1f0de0726dc55b835bb69f1353556acb7af89b31f96bf2e805fa603a9"},
	{"Porta_Nigra_from_vertex_0db81b0f59.jpg", "dbb365f3ff9c4a8bdd0169de80ac411d8b37323d32b439c56e9f5fd245f8a2ac"},
	{"Porta_Nigra_from_vertex_normal_0403fb8e5c.jpg", "05d1e77ba6a6a3fd488076574563462280179b69b349b30330bef7c79085b2f8"},
	{"qilin.mtl", "5662ade08a7ae1a0e12ea398f991d82159e8716ad9ca83c4b865bfd38c91b755"},
	{"qilin.obj", "6ac5ad52221dc860226070c3c1e4d695dc74da21dc56b4d90aaeb8023b5cdf0e"},
	{"qilin_1.jpg", "9f8197d5957202f79c6ca7d927aea6d16be2591f6c8a73397cc75322baff091f"},
}

func main() {
	log.SetFlags(0)
	dir := "models"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	for _, a := range assets {
		if err := fetch(http.DefaultClient, baseURL+a.name, filepath.Join(dir, a.name), a.sha256); err != nil {
			log.Fatalf("fetchmodels: %s: %v", a.name, err)
		}
	}
}

// fetch downloads url to path unless it is already there, and only keeps a
// file whose checksum matches.
func fetch(client *http.Client, url, path, want string) error {
	if sum, err := checksum(path); err == nil && sum == want {
		return nil
	}
	log.Printf("downloading %s", path)
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server said %s", resp.Status)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, hash), resp.Body)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return fmt.Errorf("checksum %s, want %s", got, want)
	}
	return os.Rename(tmp.Name(), path)
}

func checksum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
