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

// Gojenkins is a Jenkins Client in Go, that exposes the jenkins REST api in a more developer friendly way.
package gojenkins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// BasicAuth holds the credentials used for HTTP basic authentication.
type BasicAuth struct {
	Username string
	Password string
}

// Jenkins is a client for a Jenkins server. Create one with CreateJenkins and call Init.
type Jenkins struct {
	Server    string
	Version   string
	Raw       *ExecutorResponse
	Requester JenkinsRequester
}

// Loggers
var (
	Info    *log.Logger
	Warning *log.Logger
	Error   *log.Logger
)

// Init Method. Should be called after creating a Jenkins Instance.
// e.g jenkins,err := CreateJenkins("url").Init()
// HTTP Client is set here, Connection to jenkins is tested here.
func (j *Jenkins) Init(ctx context.Context) (*Jenkins, error) {
	j.initLoggers()

	// Check Connection
	j.Raw = new(ExecutorResponse)
	rsp, err := j.Requester.GetJSON(ctx, "/", j.Raw, nil)
	if err != nil {
		return nil, err
	}

	j.Version = rsp.Header.Get("X-Jenkins")
	if j.Raw == nil || rsp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("connection failed, please verify that the host and credentials are correct (status code %d)", rsp.StatusCode)
	}

	return j, nil
}

func (j *Jenkins) initLoggers() {
	Info = log.New(os.Stdout,
		"INFO: ",
		log.Ldate|log.Ltime|log.Lshortfile)

	Warning = log.New(os.Stdout,
		"WARNING: ",
		log.Ldate|log.Ltime|log.Lshortfile)

	Error = log.New(os.Stderr,
		"ERROR: ",
		log.Ldate|log.Ltime|log.Lshortfile)
}

// Info returns basic information about the Jenkins instance.
func (j *Jenkins) Info(ctx context.Context) (*ExecutorResponse, error) {
	rsp, err := j.Requester.GetJSON(ctx, "/", j.Raw, nil)
	if err != nil {
		return nil, err
	}

	// The cached version which is set in Init(), might get staled, update
	j.Version = rsp.Header.Get("X-Jenkins")

	return j.Raw, nil
}

// SafeRestart jenkins, restart will be done when there are no jobs running
func (j *Jenkins) SafeRestart(ctx context.Context) error {
	_, err := j.Requester.Post(ctx, "/safeRestart", strings.NewReader(""), struct{}{}, map[string]string{})
	return err
}

// CreateNode creates a new node (agent).
// Can be JNLPLauncher or SSHLauncher
// Example : jenkins.CreateNode("nodeName", 1, "Description", "/var/lib/jenkins", "jdk8 docker", map[string]string{"method": "JNLPLauncher", "mode": "EXCLUSIVE"})
// By Default JNLPLauncher is created
// Multiple labels should be separated by blanks
// By Default mode is NORMAL, EXCLUSIVE only builds jobs whose labels match the node
func (j *Jenkins) CreateNode(ctx context.Context, name string, numExecutors int, description string, remoteFS string, label string, options ...interface{}) (*Node, error) {
	params := map[string]string{"method": "JNLPLauncher"}

	if len(options) > 0 {
		params, _ = options[0].(map[string]string)
	}

	if _, ok := params["method"]; !ok {
		params["method"] = "JNLPLauncher"
	}

	method := params["method"]
	var launcher map[string]string
	switch method {
	case "":
		fallthrough
	case "JNLPLauncher":
		launcher = map[string]string{"stapler-class": "hudson.slaves.JNLPLauncher"}
	case "SSHLauncher":
		launcher = map[string]string{
			"stapler-class":        "hudson.plugins.sshslaves.SSHLauncher",
			"$class":               "hudson.plugins.sshslaves.SSHLauncher",
			"host":                 params["host"],
			"port":                 params["port"],
			"credentialsId":        params["credentialsId"],
			"jvmOptions":           params["jvmOptions"],
			"javaPath":             params["javaPath"],
			"prefixStartSlaveCmd":  params["prefixStartSlaveCmd"],
			"suffixStartSlaveCmd":  params["suffixStartSlaveCmd"],
			"maxNumRetries":        params["maxNumRetries"],
			"retryWaitTime":        params["retryWaitTime"],
			"launchTimeoutSeconds": params["launchTimeoutSeconds"],
			"type":                 "hudson.slaves.DumbSlave",
			"stapler-class-bag":    "true"}
	default:
		return nil, errors.New("launcher method not supported")
	}

	mode := params["mode"]
	switch MODE(mode) {
	case "":
		mode = string(NORMAL)
	case NORMAL, EXCLUSIVE:
	default:
		return nil, errors.New("node mode not supported: " + mode)
	}

	node := &Node{Jenkins: j, Raw: new(NodeResponse), Base: "/computer/" + name}
	NODE_TYPE := "hudson.slaves.DumbSlave$DescriptorImpl"
	qr := map[string]string{
		"name": name,
		"type": NODE_TYPE,
		"json": makeJson(map[string]interface{}{
			"name":               name,
			"nodeDescription":    description,
			"remoteFS":           remoteFS,
			"numExecutors":       numExecutors,
			"mode":               mode,
			"type":               NODE_TYPE,
			"labelString":        label,
			"retentionsStrategy": map[string]string{"stapler-class": "hudson.slaves.RetentionStrategy$Always"},
			"nodeProperties":     map[string]string{"stapler-class-bag": "true"},
			"launcher":           launcher,
		}),
	}

	resp, err := j.Requester.Post(ctx, "/computer/doCreateItem", nil, nil, qr)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 400 {
		_, err := node.Poll(ctx)
		if err != nil {
			return nil, err
		}
		return node, nil
	}
	return nil, errors.New(strconv.Itoa(resp.StatusCode))
}

// DeleteNode deletes a Jenkins slave node.
func (j *Jenkins) DeleteNode(ctx context.Context, name string) (bool, error) {
	node := Node{Jenkins: j, Raw: new(NodeResponse), Base: "/computer/" + name}
	return node.Delete(ctx)
}

// CreateFolder creates a new folder.
// This folder can be nested in other parent folders
// Example: jenkins.CreateFolder("newFolder", "grandparentFolder", "parentFolder")
func (j *Jenkins) CreateFolder(ctx context.Context, name string, parents ...string) (*Folder, error) {
	base := ""
	if len(parents) > 0 {
		base = "/job/" + strings.Join(parents, "/job/")
	}

	folderObj := &Folder{Jenkins: j, Raw: new(FolderResponse), Base: base}
	folder, err := folderObj.Create(ctx, name)
	if err != nil {
		return nil, err
	}
	return folder, nil
}

// CreateJobInFolder creates a new job in the folder.
// Example: jenkins.CreateJobInFolder("<config></config>", "newJobName", "myFolder", "parentFolder")
func (j *Jenkins) CreateJobInFolder(ctx context.Context, config string, jobName string, parentIDs ...string) (*Job, error) {
	jobObj := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + strings.Join(append(parentIDs, jobName), "/job/")}
	qr := map[string]string{
		"name": jobName,
	}
	job, err := jobObj.Create(ctx, config, qr)
	if err != nil {
		return nil, err
	}
	return job, nil
}

// CreateJob creates a new job from a config file.
// Method takes XML string as first parameter, and if the name is not specified in the config file
// takes name as string as second parameter
// e.g jenkins.CreateJob("<config></config>","newJobName")
func (j *Jenkins) CreateJob(ctx context.Context, config string, options ...interface{}) (*Job, error) {
	qr := make(map[string]string)
	if len(options) > 0 {
		qr["name"] = options[0].(string)
	} else {
		return nil, errors.New("Error Creating Job, job name is missing")
	}
	jobObj := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + qr["name"]}
	job, err := jobObj.Create(ctx, config, qr)
	if err != nil {
		return nil, err
	}
	return job, nil
}

// UpdateJob updates an existing job's configuration.
// If a job exists, update its config.
func (j *Jenkins) UpdateJob(ctx context.Context, job string, config string) *Job {
	jobObj := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + job}
	_ = jobObj.UpdateConfig(ctx, config)
	return &jobObj
}

// RenameJob renames a job.
// First parameter job old name, second parameter job new name.
func (j *Jenkins) RenameJob(ctx context.Context, job string, name string) *Job {
	jobObj := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + job}
	_, _ = jobObj.Rename(ctx, name)
	return &jobObj
}

// CopyJob creates a copy of a job.
// First parameter Name of the job to copy from, Second parameter new job name.
func (j *Jenkins) CopyJob(ctx context.Context, copyFrom string, newName string) (*Job, error) {
	job := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + copyFrom}
	_, err := job.Poll(ctx)
	if err != nil {
		return nil, err
	}
	return job.Copy(ctx, newName)
}

// DeleteJob deletes a job.
func (j *Jenkins) DeleteJob(ctx context.Context, name string) (bool, error) {
	job := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + name}
	return job.Delete(ctx)
}

// GetJobObj returns a job object without querying Jenkins.
func (j *Jenkins) GetJobObj(ctx context.Context, name string) *Job {
	return &Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + name}
}

// BuildJob invokes a job.
// First parameter job name, second parameter is optional Build parameters.
// Returns queue id
func (j *Jenkins) BuildJob(ctx context.Context, name string, params map[string]string) (int64, error) {
	job := j.GetJobObj(ctx, name)
	return job.InvokeSimple(ctx, params)
}

// BuildJobInFolder invokes a job located in (nested) folders.
// First parameter job name, second parameter is optional Build parameters and the last parameters are the folder names.
// Returns queue id
func (j *Jenkins) BuildJobInFolder(ctx context.Context, name string, params map[string]string, parentIDs ...string) (int64, error) {
	job := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + strings.Join(append(parentIDs, name), "/job/")}
	return job.InvokeSimple(ctx, params)
}

// GetBuildFromQueueID waits until a queued task is assigned a build number (this can
// take a few seconds) and returns the build object. It returns an error if the queue
// item is cancelled or disappears, or when ctx is done.
func (j *Jenkins) GetBuildFromQueueID(ctx context.Context, job *Job, queueid int64) (*Build, error) {
	task, err := j.GetQueueItem(ctx, queueid)
	if err != nil {
		return nil, err
	}
	// Jenkins queue API has about 4.7second quiet period
	for task.Raw.Executable.Number == 0 {
		if task.Raw.Cancelled {
			return nil, fmt.Errorf("queue item %d was cancelled", queueid)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1000 * time.Millisecond):
		}
		status, err := task.Poll(ctx)
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("queue item %d is no longer available: status %d", queueid, status)
		}
	}

	build, err := job.GetBuild(ctx, task.Raw.Executable.Number)
	if err != nil {
		return nil, err
	}
	return build, nil
}

// GetNode retrieves a node (agent) by its name.
func (j *Jenkins) GetNode(ctx context.Context, name string) (*Node, error) {
	node := Node{Jenkins: j, Raw: new(NodeResponse), Base: "/computer/" + name}
	status, err := node.Poll(ctx)
	if err != nil {
		return nil, err
	}
	if status == 200 {
		return &node, nil
	}
	return nil, errors.New("no node found")
}

// GetLabel retrieves a label by its name.
func (j *Jenkins) GetLabel(ctx context.Context, name string) (*Label, error) {
	label := Label{Jenkins: j, Raw: new(LabelResponse), Base: "/label/" + name}
	status, err := label.Poll(ctx)
	if err != nil {
		return nil, err
	}
	if status == 200 {
		return &label, nil
	}
	return nil, errors.New("no label found")
}

// GetBuild retrieves a specific build by job name and build number.
func (j *Jenkins) GetBuild(ctx context.Context, jobName string, number int64) (*Build, error) {
	job, err := j.GetJob(ctx, jobName)
	if err != nil {
		return nil, err
	}
	build, err := job.GetBuild(ctx, number)

	if err != nil {
		return nil, err
	}
	return build, nil
}

// GetJob retrieves a job by its ID. Parent IDs can be provided for nested jobs.
func (j *Jenkins) GetJob(ctx context.Context, id string, parentIDs ...string) (*Job, error) {
	job := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + strings.Join(append(parentIDs, id), "/job/")}
	status, err := job.Poll(ctx)
	if err != nil {
		return nil, err
	}
	if status == 200 {
		return &job, nil
	}
	return nil, errors.New(strconv.Itoa(status))
}

// GetSubJob retrieves a nested job within a parent job or folder.
func (j *Jenkins) GetSubJob(ctx context.Context, parentId string, childId string) (*Job, error) {
	job := Job{Jenkins: j, Raw: new(JobResponse), Base: "/job/" + parentId + "/job/" + childId}
	status, err := job.Poll(ctx)
	if err != nil {
		return nil, fmt.Errorf("trouble polling job: %v", err)
	}
	if status == 200 {
		return &job, nil
	}
	return nil, errors.New(strconv.Itoa(status))
}

// GetFolder retrieves a folder by its ID. Parent folder IDs can be provided for nested folders.
func (j *Jenkins) GetFolder(ctx context.Context, id string, parents ...string) (*Folder, error) {
	folder := Folder{Jenkins: j, Raw: new(FolderResponse), Base: "/job/" + strings.Join(append(parents, id), "/job/")}
	status, err := folder.Poll(ctx)
	if err != nil {
		return nil, fmt.Errorf("trouble polling folder: %v", err)
	}
	if status == 200 {
		return &folder, nil
	}
	return nil, errors.New(strconv.Itoa(status))
}

// GetAllNodes retrieves all nodes (agents) in Jenkins.
func (j *Jenkins) GetAllNodes(ctx context.Context) ([]*Node, error) {
	computers := new(Computers)

	qr := map[string]string{
		"depth": "1",
	}

	_, err := j.Requester.GetJSON(ctx, "/computer", computers, qr)
	if err != nil {
		return nil, err
	}

	nodes := make([]*Node, len(computers.Computers))
	for i, node := range computers.Computers {
		nodes[i] = &Node{Jenkins: j, Raw: node, Base: "/computer/" + node.DisplayName}
	}

	return nodes, nil
}

// GetAllBuildIds gets all build numbers and URLs for a specific job.
// There are only build IDs here,
// To get all the other info of the build use jenkins.GetBuild(job,buildNumber)
// or job.GetBuild(buildNumber)
func (j *Jenkins) GetAllBuildIds(ctx context.Context, job string) ([]JobBuild, error) {
	jobObj, err := j.GetJob(ctx, job)
	if err != nil {
		return nil, err
	}
	return jobObj.GetAllBuildIds(ctx)
}

// GetAllJobNames gets only an array of job names, color and URL of the top-level jobs
// (folders are returned as entries, not descended into).
// Does not query each single Job.
func (j *Jenkins) GetAllJobNames(ctx context.Context) ([]InnerJob, error) {
	exec := Executor{Raw: new(ExecutorResponse)}
	_, err := j.Requester.GetJSON(ctx, "/", exec.Raw, nil)

	if err != nil {
		return nil, err
	}

	return exec.Raw.Jobs, nil
}

// GetAllJobs gets all top-level job objects (folders are not descended into).
// Each job will be queried.
func (j *Jenkins) GetAllJobs(ctx context.Context) ([]*Job, error) {
	exec := Executor{Raw: new(ExecutorResponse)}
	_, err := j.Requester.GetJSON(ctx, "/", exec.Raw, nil)

	if err != nil {
		return nil, err
	}

	jobs := make([]*Job, len(exec.Raw.Jobs))
	for i, job := range exec.Raw.Jobs {
		ji, err := j.GetJob(ctx, job.Name)
		if err != nil {
			return nil, err
		}
		jobs[i] = ji
	}
	return jobs, nil
}

// jobTreeNode is a job as returned by a tree query. Jobs is non-nil (possibly empty) only for
// containers such as folders and multibranch projects.
type jobTreeNode struct {
	InnerJob
	Jobs []json.RawMessage `json:"jobs"`
}

// GetAllJobNamesRecursive returns name, color and URL of every job on the server, descending into
// folders and multibranch projects. Only the jobs themselves are returned, not the containers
// holding them; use InnerJob.FullName to tell them apart. It issues one request per container
// and does not query each single Job.
func (j *Jenkins) GetAllJobNamesRecursive(ctx context.Context) ([]InnerJob, error) {
	var all []InnerJob
	if err := j.collectJobs(ctx, "", "", &all); err != nil {
		return nil, err
	}
	return all, nil
}

func (j *Jenkins) collectJobs(ctx context.Context, base string, parentFullName string, all *[]InnerJob) error {
	var resp struct {
		Jobs []jobTreeNode `json:"jobs"`
	}
	endpoint := base
	if endpoint == "" {
		endpoint = "/"
	}
	_, err := j.Requester.GetJSON(ctx, endpoint, &resp, map[string]string{"tree": "jobs[name,url,color,_class,jobs[name]]"})
	if err != nil {
		return err
	}
	for _, item := range resp.Jobs {
		fullName := item.Name
		if parentFullName != "" {
			fullName = parentFullName + "/" + item.Name
		}
		if item.Jobs == nil {
			job := item.InnerJob
			job.FullName = fullName
			*all = append(*all, job)
			continue
		}
		if err := j.collectJobs(ctx, base+"/job/"+item.Name, fullName, all); err != nil {
			return err
		}
	}
	return nil
}

// GetAllJobsRecursive returns all jobs on the server, descending into folders and multibranch
// projects (see GetAllJobNamesRecursive). Each job will be queried.
func (j *Jenkins) GetAllJobsRecursive(ctx context.Context) ([]*Job, error) {
	names, err := j.GetAllJobNamesRecursive(ctx)
	if err != nil {
		return nil, err
	}
	jobs := make([]*Job, len(names))
	for i, n := range names {
		path := strings.Split(n.FullName, "/")
		job, err := j.GetJob(ctx, path[len(path)-1], path[:len(path)-1]...)
		if err != nil {
			return nil, err
		}
		jobs[i] = job
	}
	return jobs, nil
}

// GetQueue returns the build queue.
func (j *Jenkins) GetQueue(ctx context.Context) (*Queue, error) {
	q := &Queue{Jenkins: j, Raw: new(queueResponse), Base: j.GetQueueUrl()}
	_, err := q.Poll(ctx)
	if err != nil {
		return nil, err
	}
	return q, nil
}

// GetQueueUrl returns the URL path of the build queue.
func (j *Jenkins) GetQueueUrl() string {
	return "/queue"
}

// GetQueueItem returns a single queue Task
func (j *Jenkins) GetQueueItem(ctx context.Context, id int64) (*Task, error) {
	t := &Task{Raw: new(taskResponse), Jenkins: j, Base: j.getQueueItemURL(id)}
	status, err := t.Poll(ctx)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("queue item %d not found: status %d (it may have been cancelled or expired)", id, status)
	}
	return t, nil
}

func (j *Jenkins) getQueueItemURL(id int64) string {
	return fmt.Sprintf("/queue/item/%d", id)
}

// GetArtifactData gets artifact data by hash.
func (j *Jenkins) GetArtifactData(ctx context.Context, id string) (*FingerPrintResponse, error) {
	fp := FingerPrint{Jenkins: j, Base: "/fingerprint/", Id: id, Raw: new(FingerPrintResponse)}
	return fp.GetInfo(ctx)
}

// GetPlugins returns the list of all plugins installed on the Jenkins server.
// You can supply depth parameter, to limit how much data is returned.
func (j *Jenkins) GetPlugins(ctx context.Context, depth int) (*Plugins, error) {
	p := Plugins{Jenkins: j, Raw: new(PluginResponse), Base: "/pluginManager", Depth: depth}
	_, err := p.Poll(ctx)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// UninstallPlugin plugin otherwise returns error
func (j *Jenkins) UninstallPlugin(ctx context.Context, name string) error {
	url := fmt.Sprintf("/pluginManager/plugin/%s/doUninstall", name)
	resp, err := j.Requester.Post(ctx, url, strings.NewReader(""), struct{}{}, map[string]string{})
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("invalid status code returned: %d", resp.StatusCode)
	}
	return nil
}

// HasPlugin checks if the plugin is installed on the server.
// Depth level 1 is used. If you need to go deeper, you can use GetPlugins, and iterate through them.
func (j *Jenkins) HasPlugin(ctx context.Context, name string) (*Plugin, error) {
	p, err := j.GetPlugins(ctx, 1)

	if err != nil {
		return nil, err
	}
	return p.Contains(name), nil
}

// InstallPlugin with given version and name
func (j *Jenkins) InstallPlugin(ctx context.Context, name string, version string) error {
	xml := fmt.Sprintf(`<jenkins><install plugin="%s@%s" /></jenkins>`, name, version)
	resp, err := j.Requester.PostXML(ctx, "/pluginManager/installNecessaryPlugins", xml, j.Raw, map[string]string{})
	if err != nil {
		return err
	}

	if resp.StatusCode != 200 {
		return fmt.Errorf("invalid status code returned: %d", resp.StatusCode)
	}
	return nil
}

// ValidateFingerPrint verifies a fingerprint.
func (j *Jenkins) ValidateFingerPrint(ctx context.Context, id string) (bool, error) {
	fp := FingerPrint{Jenkins: j, Base: "/fingerprint/", Id: id, Raw: new(FingerPrintResponse)}
	valid, err := fp.Valid(ctx)
	if err != nil {
		return false, err
	}
	if valid {
		return true, nil
	}
	return false, nil
}

// GetView retrieves a view by its name.
func (j *Jenkins) GetView(ctx context.Context, name string) (*View, error) {
	url := "/view/" + name
	view := View{Jenkins: j, Raw: new(ViewResponse), Base: url}
	_, err := view.Poll(ctx)
	if err != nil {
		return nil, err
	}
	return &view, nil
}

// GetAllViews retrieves all views in Jenkins.
func (j *Jenkins) GetAllViews(ctx context.Context) ([]*View, error) {
	_, err := j.Poll(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]*View, len(j.Raw.Views))
	for i, v := range j.Raw.Views {
		view, err := j.GetView(ctx, v.Name)
		if err != nil {
			return nil, err
		}
		views[i] = view
	}
	return views, nil
}

// DeleteView deletes the view with the given name.
func (j *Jenkins) DeleteView(ctx context.Context, name string) error {
	endpoint := fmt.Sprintf("/view/%s/doDelete", name)
	r, err := j.Requester.Post(ctx, endpoint, nil, nil, nil)

	if err != nil {
		return err
	}

	if r.StatusCode == 200 {
		return nil
	}
	return errors.New(strconv.Itoa(r.StatusCode))
}

// CreateView creates a new view.
// First Parameter - name of the View
// Second parameter - Type
// Possible Types:
//
//	gojenkins.LIST_VIEW
//	gojenkins.NESTED_VIEW
//	gojenkins.MY_VIEW
//	gojenkins.DASHBOARD_VIEW
//	gojenkins.PIPELINE_VIEW
//
// Example: jenkins.CreateView("newView",gojenkins.LIST_VIEW)
func (j *Jenkins) CreateView(ctx context.Context, name string, viewType string) (*View, error) {
	view := &View{Raw: new(ViewResponse)}
	endpoint := "/createView"
	data := map[string]string{
		"name":   name,
		"mode":   viewType,
		"Submit": "OK",
		"json": makeJson(map[string]string{
			"name": name,
			"mode": viewType,
		}),
	}
	r, err := j.Requester.Post(ctx, endpoint, nil, view.Raw, data)

	if err != nil {
		return nil, err
	}

	if r.StatusCode == 200 {
		return j.GetView(ctx, name)
	}
	return nil, errors.New(strconv.Itoa(r.StatusCode))
}

// Poll fetches the latest Jenkins data.
func (j *Jenkins) Poll(ctx context.Context) (int, error) {
	resp, err := j.Requester.GetJSON(ctx, "/", j.Raw, nil)
	if err != nil {
		return 0, err
	}
	return resp.StatusCode, nil
}

// CreateJenkins creates a new Jenkins instance.
// Optional parameters are: client, username, password or token
// After creating an instance call init method.
func CreateJenkins(client *http.Client, base string, auth ...interface{}) *Jenkins {
	j := &Jenkins{}
	base = strings.TrimSuffix(base, "/")
	j.Server = base
	requester := &Requester{Base: base, SslVerify: true, Client: client}
	if requester.Client == nil {
		requester.Client = http.DefaultClient
	}
	if len(auth) == 2 {
		requester.BasicAuth = &BasicAuth{Username: auth[0].(string), Password: auth[1].(string)}
	}
	j.Requester = requester
	return j
}

//DefaultJenkins builds and returns a JenkinsClient.
// Takes optional functional parameters to customize the JenkinsClient.
func DefaultJenkins(base string, customize ...func(*Jenkins)) (*Jenkins, error) {
	j := &Jenkins{}
	j.Server = strings.TrimSuffix(base, "/")
	j.Requester = &Requester{Base: base, SslVerify: true}
	j.Requester.Client = http.DefaultClient

	for _, option := range customize {
		option(j)
	}

	return j.Init()

}

//WithClient supports using a custom http.Client instance. This method needs to be invoked optionally with DefaultJenkins()
func WithClient(client *http.Client) func(*Jenkins) {
	return func(j *Jenkins) {
		if j.Requester == nil {
			fmt.Print("Nil Requester passed")
		} else {
			j.Requester.Client = client
		}
	}
}

//WithBasicAuth supports passing username and password. This method needs to be invoked optionally with DefaultJenkins()
func WithBasicAuth(username, password string) func(*Jenkins) {
	return func(j *Jenkins) {
		j.Requester.BasicAuth = &BasicAuth{Username: username, Password: password}
	}
}

//WithSslVerify supports enabling/disabling sslVerify option. This method needs to be invoked optionally with DefaultJenkins()
func WithSslVerify(sslVerify bool) func(*Jenkins) {
	return func(j *Jenkins) {
		j.Requester.SslVerify = sslVerify
	}
}
