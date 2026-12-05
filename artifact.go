// Copyright 2015 Vadim Kravcenko
//
// Licensed under the Apache License, Version 2.0 (the "License"): you may
// not use this file except in compliance with the License. You may obtain
// a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
// WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
// License for the specific language governing permissions and limitations
// under the License.

package gojenkins

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
)

// Artifact represents a build artifact.
type Artifact struct {
	Jenkins  *Jenkins
	Build    *Build
	FileName string
	Path     string
}

// GetData returns the raw byte data of the Artifact.
func (a Artifact) GetData(ctx context.Context) ([]byte, error) {
	var data string
	response, err := a.Jenkins.Requester.Get(ctx, a.Path, &data, nil)

	if err != nil {
		return nil, err
	}

	code := response.StatusCode
	if code != 200 {
		Error.Printf("Jenkins responded with StatusCode: %d", code)
		return nil, errors.New("could not get File Contents")
	}
	return []byte(data), nil
}

// Save artifact to a specific path, using your own filename.
// The artifact is streamed to disk, so large artifacts are not held in memory.
func (a Artifact) Save(ctx context.Context, path string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		Warning.Println("Local Copy already exists, Overwriting...")
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return false, err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()

	response, err := a.Jenkins.Requester.Get(ctx, a.Path, tmp, nil)
	closeErr := tmp.Close()
	if err != nil || response == nil || response.StatusCode != 200 {
		return false, errors.New("no data received, not saving file")
	}
	if closeErr != nil {
		return false, closeErr
	}

	if err = os.Chmod(tmpName, 0644); err != nil {
		return false, err
	}
	if err = os.Rename(tmpName, path); err != nil {
		return false, err
	}

	_, err = a.validateDownload(ctx, path)
	if err != nil {
		return false, err
	}
	return true, nil
}

// SaveToDir saves the Artifact to a directory using the Artifact filename.
func (a Artifact) SaveToDir(ctx context.Context, dir string) (bool, error) {
	if _, err := os.Stat(dir); err != nil {
		Error.Printf("can't save artifact: directory %s does not exist", dir)
		return false, fmt.Errorf("can't save artifact: directory %s does not exist", dir)
	}
	saved, err := a.Save(ctx, path.Join(dir, a.FileName))
	if err != nil {
		return saved, err
	}
	return saved, nil
}

// Compare Remote and local MD5
func (a Artifact) validateDownload(ctx context.Context, path string) (bool, error) {
	localHash := a.getMD5local(path)

	fp := FingerPrint{Jenkins: a.Jenkins, Base: "/fingerprint/", Id: localHash, Raw: new(FingerPrintResponse)}

	valid, err := fp.ValidateForBuild(ctx, a.FileName, a.Build)

	if err != nil {
		return false, err
	}
	if !valid {
		return false, errors.New("fingerprint of the downloaded artifact could not be verified")
	}
	return true, nil
}

// Get Local MD5
func (a Artifact) getMD5local(path string) string {
	h := md5.New()
	localFile, err := os.Open(path)
	if err != nil {
		return ""
	}
	buffer := make([]byte, 1<<20)
	defer func() { _ = localFile.Close() }()
	n, err := localFile.Read(buffer)
	for err == nil {
		h.Write(buffer[0:n])
		n, err = localFile.Read(buffer)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
