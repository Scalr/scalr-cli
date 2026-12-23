package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"

	"golang.org/x/mod/semver"
)

func fetchUpdate(url string) ([]byte, error) {
	response, err := scalrHTTPClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, response.Status)
	}
	return io.ReadAll(response.Body)
}

func runUpdate() {
	body, err := fetchUpdate("https://api.github.com/repos/" + cliRepo + "/releases/latest")
	checkErr(err)
	var release struct {
		Tag string `json:"tag_name"`
	}
	checkErr(json.Unmarshal(body, &release))

	tag := release.Tag
	if tag == "" || semver.Canonical(tag) != tag || semver.Prerelease(tag) != "" {
		checkErr(fmt.Errorf("invalid stable release tag %q", tag))
	}
	current := "v" + strings.TrimPrefix(versionCLI, "v")
	if !semver.IsValid(current) {
		checkErr(fmt.Errorf("cannot determine installed version from %q", versionCLI))
	}
	latest := strings.TrimPrefix(tag, "v")
	switch semver.Compare(tag, current) {
	case -1:
		checkErr(fmt.Errorf("refusing to downgrade from %s to %s", current, tag))
	case 0:
		fmt.Printf("Binary is already at latest version, which is %s \n", latest)
		return
	}

	fmt.Printf("Downloading version %s... \n", latest)
	filename := fmt.Sprintf("scalr-cli_%s_%s_%s.zip", latest, runtime.GOOS, runtime.GOARCH)
	body, err = fetchUpdate("https://github.com/" + cliRepo + "/releases/download/" + tag + "/" + filename)
	checkErr(err)
	checkErr(verifyUpdate(tag, filename, body))

	zipReader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	checkErr(err)

	fmt.Println("Replacing current binary with downloaded version... ")

	for _, zipFile := range zipReader.File {

		if zipFile.Name != "scalr" {
			continue
		}

		f, err := zipFile.Open()
		checkErr(err)
		defer f.Close()

		unzippedFileBytes, err := io.ReadAll(f)
		checkErr(err)

		e, err := os.Executable()
		checkErr(err)

		//Delete current binary to make way for the new one
		err = os.Remove(e)
		checkErr(err)

		out, err := os.OpenFile(e, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0755)
		checkErr(err)
		defer out.Close()

		_, err = out.Write(unzippedFileBytes)
		checkErr(err)
		out.Sync()

		fmt.Printf("All done! Your binary is now at version %s \n", latest)

	}
}
