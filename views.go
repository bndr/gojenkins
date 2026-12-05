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
	"errors"
	"strconv"
)

// View represents a Jenkins view that organizes jobs.
type View struct {
	Raw     *ViewResponse
	Jenkins *Jenkins
	Base    string
}

// ViewResponse represents the JSON response from the Jenkins API for a view.
type ViewResponse struct {
	Description string        `json:"description"`
	Jobs        []InnerJob    `json:"jobs"`
	Name        string        `json:"name"`
	Property    []interface{} `json:"property"`
	URL         string        `json:"url"`
}

// View type constants for creating different types of views.
var (
	LIST_VIEW      = "hudson.model.ListView"
	NESTED_VIEW    = "hudson.plugins.nested_view.NestedView"
	MY_VIEW        = "hudson.model.MyView"
	DASHBOARD_VIEW = "hudson.plugins.view.dashboard.Dashboard"
	PIPELINE_VIEW  = "au.com.centrumsystems.hudson.plugin.buildpipeline.BuildPipelineView"
)

// AddJob adds a job to the view. Returns true if the job was added successfully, otherwise false.
func (v *View) AddJob(ctx context.Context, name string) (bool, error) {
	url := "/addJobToView"
	qr := map[string]string{"name": name}
	resp, err := v.Jenkins.Requester.Post(ctx, v.Base+url, nil, nil, qr)
	if err != nil {
		return false, err
	}
	if resp.StatusCode == 200 {
		return true, nil
	}
	return false, errors.New(strconv.Itoa(resp.StatusCode))
}

// DeleteJob removes a job from the view. Returns true if the job was removed successfully, otherwise false.
func (v *View) DeleteJob(ctx context.Context, name string) (bool, error) {
	url := "/removeJobFromView"
	qr := map[string]string{"name": name}
	resp, err := v.Jenkins.Requester.Post(ctx, v.Base+url, nil, nil, qr)
	if err != nil {
		return false, err
	}
	if resp.StatusCode == 200 {
		return true, nil
	}
	return false, errors.New(strconv.Itoa(resp.StatusCode))
}

// GetDescription returns the description of the view.
func (v *View) GetDescription() string {
	return v.Raw.Description
}

// GetJobs returns all jobs in the view.
func (v *View) GetJobs() []InnerJob {
	return v.Raw.Jobs
}

// GetName returns the name of the view.
func (v *View) GetName() string {
	return v.Raw.Name
}

// GetUrl returns the URL of the view.
func (v *View) GetUrl() string {
	return v.Raw.URL
}

// Poll fetches the latest view data from Jenkins.
func (v *View) Poll(ctx context.Context) (int, error) {
	response, err := v.Jenkins.Requester.GetJSON(ctx, v.Base, v.Raw, nil)
	if err != nil {
		return 0, err
	}
	return response.StatusCode, nil
}
