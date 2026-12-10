# Jenkins API Client for Go

[![GoDoc](https://godoc.org/github.com/bndr/gojenkins?status.svg)](https://godoc.org/github.com/bndr/gojenkins)
[![Go Report Cart](https://goreportcard.com/badge/github.com/bndr/gojenkins)](https://goreportcard.com/report/github.com/bndr/gojenkins)
[![Build Status](https://travis-ci.org/bndr/gojenkins.svg?branch=master)](https://travis-ci.org/bndr/gojenkins)

## About

Jenkins is the most popular Open Source Continuous Integration system. This Library will help you interact with Jenkins in a more developer-friendly way.

These are some of the features that are currently implemented:

* Get information on test-results of completed/failed build
* Ability to query Nodes, and manipulate them. Start, Stop, set Offline.
* Ability to query Jobs, and manipulate them.
* Get Plugins, Builds, Artifacts, Fingerprints
* Validate Fingerprints of Artifacts
* Create and Delete Users
* Get Current Queue, Cancel Tasks
* Create and Revoke API Tokens
* etc. For all methods go to GoDoc Reference.

## Installation

    go get github.com/bndr/gojenkins

## CLI

For users that would like CLI based on gojenkins, follow the steps below:

   ```
   $ cd cli/jenkinsctl
   $ make
   ```
## Usage

```go

import (
  "github.com/bndr/gojenkins"
  "context"
  "time"
  "fmt"
)

ctx := context.Background()
jenkins := gojenkins.CreateJenkins(nil, "http://localhost:8080/", "admin", "admin")
// Provide CA certificate if server is using self-signed certificate
// caCert, _ := ioutil.ReadFile("/tmp/ca.crt")
// jenkins.Requester.CACert = caCert
_, err := jenkins.Init(ctx)


if err != nil {
  panic("Something Went Wrong")
}

job, err := jenkins.GetJob(ctx, "#jobname")
if err != nil {
  panic(err)
}
queueid, err := job.InvokeSimple(ctx, params) // or  jenkins.BuildJob(ctx, "#jobname", params)
if err != nil {
  panic(err)
}
build, err := jenkins.GetBuildFromQueueID(ctx, job, queueid)
if err != nil {
  panic(err)
}

// Wait for build to finish
for build.IsRunning(ctx) {
  time.Sleep(5000 * time.Millisecond)
  build.Poll(ctx)
}

fmt.Printf("build number %d with result: %v\n", build.GetBuildNumber(), build.GetResult())

```

API Reference: https://godoc.org/github.com/bndr/gojenkins

## Examples

For all of the examples below first create a jenkins object
```go
import "github.com/bndr/gojenkins"

jenkins, _ := gojenkins.CreateJenkins(nil, "http://localhost:8080/", "admin", "admin").Init(ctx)
```

or if you don't need authentication:

```go
jenkins, _ := gojenkins.CreateJenkins(nil, "http://localhost:8080/").Init(ctx)
```

you can also specify your own `http.Client` (for instance, providing your own SSL configurations):

```go
client := &http.Client{ ... }
jenkins, := gojenkins.CreateJenkins(client, "http://localhost:8080/").Init(ctx)
```

By default, `gojenkins` will use the `http.DefaultClient` if none is passed into the `CreateJenkins()`
function.

You can also use the below way

```go
jenkinsClient,err := gojenkins.DefaultJenkins("http://localhost:8080/")

if err!=nil{
  panic("Unable to Create a GoJenkins client. Caught this error ",err.Error())
}
```

or if you need Basic Authentication:

```go
jenkinsClient,err := gojenkins.DefaultJenkins("http://localhost:8080/",gojenkins.WithBasicAuth("admin","admin"))
if err!=nil{
  panic("Unable to Create a GoJenkins client. Caught this error ",err.Error())
}
```

or if you need to use a Custom Http Client

```go
jenkinsClient,err := gojenkins.DefaultJenkins("http://localhost:8080/",gojenkins.WithClient(httpClient))

if err!=nil{
  panic("Unable to Create a GoJenkins client. Caught this error ",err.Error())
}
```

or if you need to pass in your own Customization

```go
func myJenkinsClientCustomization() func(*Jenkins){
  	return func(j *Jenkins) {
      //Modfify "j" as per your requirements. 
      // You may choose to pass in parameters as well 
	}
}

jenkinsClient,err := gojenkins.DefaultJenkins("http://localhost:8080/",myJenkinsClientCustomization)

if err!=nil{
  panic("Unable to Create a GoJenkins client. Caught this error ",err.Error())
}
```



### Check Status of all nodes

```go
nodes := jenkins.GetAllNodes(ctx)

for _, node := range nodes {

  // Fetch Node Data
  node.Poll(ctx)
	if node.IsOnline(ctx) {
		fmt.Println("Node is Online")
	}
}

```

### Get all Builds for specific Job, and check their status

```go
jobName := "someJob"
builds, err := jenkins.GetAllBuildIds(ctx, jobName)

if err != nil {
  panic(err)
}

for _, build := range builds {
  buildId := build.Number
  data, err := jenkins.GetBuild(ctx, jobName, buildId)

  if err != nil {
    panic(err)
  }

	if "SUCCESS" == data.GetResult(ctx) {
		fmt.Println("This build succeeded")
	}
}

// Get Last Successful/Failed/Stable Build for a Job
job, err := jenkins.GetJob(ctx, "someJob")

if err != nil {
  panic(err)
}

job.GetLastSuccessfulBuild(ctx)
job.GetLastStableBuild(ctx)

```

### Get Current Tasks in Queue, and the reason why they're in the queue

```go

tasks := jenkins.GetQueue(ctx)

for _, task := range tasks {
	fmt.Println(task.GetWhy(ctx))
}

```

### Create View and add Jobs to it

```go

view, err := jenkins.CreateView(ctx, "test_view", gojenkins.LIST_VIEW)

if err != nil {
  panic(err)
}

status, err := view.AddJob(ctx, "jobName")

if status != nil {
  fmt.Println("Job has been added to view")
}

```

### Create nested Folders and create Jobs in them

```go

// Create parent folder
pFolder, err := jenkins.CreateFolder(ctx, "parentFolder")
if err != nil {
  panic(err)
}

// Create child folder in parent folder
cFolder, err := jenkins.CreateFolder(ctx, "childFolder", pFolder.GetName())
if err != nil {
  panic(err)
}

// Create job in child folder
configString := `<?xml version='1.0' encoding='UTF-8'?>
<project>
  <actions/>
  <description></description>
  <keepDependencies>false</keepDependencies>
  <properties/>
  <scm class="hudson.scm.NullSCM"/>
  <canRoam>true</canRoam>
  <disabled>false</disabled>
  <blockBuildWhenDownstreamBuilding>false</blockBuildWhenDownstreamBuilding>
  <blockBuildWhenUpstreamBuilding>false</blockBuildWhenUpstreamBuilding>
  <triggers class="vector"/>
  <concurrentBuild>false</concurrentBuild>
  <builders/>
  <publishers/>
  <buildWrappers/>
</project>`

job, err := jenkins.CreateJobInFolder(ctx, configString, "jobInFolder", pFolder.GetName(), cFolder.GetName())
if err != nil {
  panic(err)
}

if job != nil {
	fmt.Println("Job has been created in child folder")
}

```

### Get All Artifacts for a Build and Save them to a folder

```go

job, _ := jenkins.GetJob(ctx, "job")
build, _ := job.GetBuild(ctx, 1)
artifacts := build.GetArtifacts(ctx)

for _, a := range artifacts {
	a.SaveToDir("/tmp")
}

```

### To always get fresh data use the .Poll() method

```go

job, _ := jenkins.GetJob(ctx, "job")
job.Poll()

build, _ := job.getBuild(ctx, 1)
build.Poll()

```

### Create and Delete Users

```go
// Create user
user, err := jenkins.CreateUser(ctx, "username", "password", "fullname", "user@email.com")
if err != nil {
  log.Fatal(err)
}
// Delete User
err = user.Delete()
if err != nil {
  log.Fatal(err)
}
// Delete user not created by gojenkins
err = jenkins.DeleteUser("username")
```

## Create and Revoke API Tokens

```go
// Create a token for admin user
token, err := jenkins.GenerateAPIToken(ctx, "TestToken")
if err != nil {
  log.Fatal(err)
}

// Set Jenkins client to use new API token
jenkins.Requester.BasicAuth.Password = token.Value

// Revoke token that was just created
token.Revoke()

// Revoke all tokens for admin user
err = jenkins.RevokeAllAPITokens(ctx)
if err != nil {
  log.Fatal(err)
}
```

## FAQ

**Which version should I use?** Always the latest release (`go get github.com/bndr/gojenkins@latest`). Since v1.1.0 every API call takes a `context.Context` as its first argument; adding `ctx` to your calls is the only change needed when upgrading from v1.0.x.

**How do I get a job inside a folder or a multibranch pipeline?** Pass the parents as extra arguments to `GetJob`; do not put slashes in the job name.

```go
job, err := jenkins.GetJob(ctx, "child", "folder", "subfolder")  // /job/folder/job/subfolder/job/child
branch, err := jenkins.GetJob(ctx, "main", "my-multibranch")     // a branch of a multibranch pipeline
```

**How do I trigger a build and get its build number?** Triggering returns a queue item ID, not a build number. Resolve it with `GetBuildFromQueueID`, which polls until the build starts; use a context with a timeout.

```go
job, err := jenkins.GetJob(ctx, "my-job")
queueID, err := job.InvokeSimple(ctx, map[string]string{"PARAM": "value"})
build, err := jenkins.GetBuildFromQueueID(ctx, job, queueID)
fmt.Println(build.GetBuildNumber())
```

Jenkins merges identical queued requests (same job and parameters), so two quick `InvokeSimple` calls can return the same queue ID. `Job.Invoke` additionally refuses to trigger while the job is already queued.

**How do I pass file parameters?** Use `Job.Invoke(ctx, files, skipIfRunning, params, cause, securityToken)`.

**How do I scan a multibranch pipeline?** Trigger the multibranch job itself: `jenkins.GetJob(ctx, "my-multibranch")` then `job.InvokeSimple(ctx, nil)`.

**How do I stop or re-run a build?**

```go
build, err := job.GetLastBuild(ctx)
stopped, err := build.Stop(ctx)

// re-run with the same parameters
params := map[string]string{}
for _, p := range build.GetParameters() {
  params[p.Name] = fmt.Sprint(p.Value)
}
queueID, err := job.InvokeSimple(ctx, params)
```

**How do I use a self-signed certificate, a proxy or a timeout?** Pass your own `*http.Client` to `CreateJenkins`.

```go
client := &http.Client{
  Timeout:   30 * time.Second,
  Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, // or set RootCAs
}
jenkins := gojenkins.CreateJenkins(client, "https://jenkins.example.com", "user", "api-token")
```

**Which credentials should I use?** A username and an [API token](https://www.jenkins.io/doc/book/system-administration/authenticating-scripted-clients/) in place of the password. The library fetches a CSRF crumb automatically.

**Non-ASCII characters in job configs?** XML is sent as UTF-8; make sure the config string you pass is valid UTF-8.

**Can I create credential domains, nodes with credentials, or set permissions/roles?** Not yet. `CredentialsManager` works inside an existing domain, and credentials referenced by a node must already exist in Jenkins. Contributions are welcome.

For anything else, please search the existing issues first.

## Testing

    go test

## Contribute

All Contributions are welcome. The todo list is on the bottom of this README. Feel free to send a pull request.

## TODO

Although the basic features are implemented there are many optional features that are on the todo list.

* Kerberos Authentication
* Rewrite some (all?) iterators with channels

## LICENSE

Apache License 2.0
