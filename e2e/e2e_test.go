//go:build e2e

// Package e2e runs the public API of gojenkins against a real Jenkins server.
//
// Start the server with e2e/run.sh (or point JENKINS_URL, JENKINS_USER and JENKINS_PASSWORD at
// your own disposable instance), then run: go test -tags e2e ./e2e/...
// The tests only use the exported API and create uniquely named objects, so they can be re-run.
package e2e

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bndr/gojenkins"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testTimeout = 3 * time.Minute

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func newClient(t *testing.T) (context.Context, *gojenkins.Jenkins) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	t.Cleanup(cancel)
	j := gojenkins.CreateJenkins(nil, env("JENKINS_URL", "http://localhost:8080"),
		env("JENKINS_USER", "admin"), env("JENKINS_PASSWORD", "admin"))
	_, err := j.Init(ctx)
	require.NoError(t, err, "Jenkins must be reachable; start it with e2e/run.sh")
	return ctx, j
}

func uniqueName(prefix string) string {
	return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
}

func freestyleConfig(description, command string) string {
	return fmt.Sprintf(`<?xml version='1.1' encoding='UTF-8'?>
<project>
  <description>%s</description>
  <properties>
    <hudson.model.ParametersDefinitionProperty>
      <parameterDefinitions>
        <hudson.model.StringParameterDefinition>
          <name>GREETING</name>
          <defaultValue>hello</defaultValue>
        </hudson.model.StringParameterDefinition>
      </parameterDefinitions>
    </hudson.model.ParametersDefinitionProperty>
  </properties>
  <scm class="hudson.scm.NullSCM"/>
  <canRoam>true</canRoam>
  <builders>
    <hudson.tasks.Shell><command>%s</command></hudson.tasks.Shell>
  </builders>
</project>`, description, command)
}

func pipelineConfig(script string) string {
	return fmt.Sprintf(`<?xml version='1.1' encoding='UTF-8'?>
<flow-definition plugin="workflow-job">
  <definition class="org.jenkinsci.plugins.workflow.cps.CpsFlowDefinition" plugin="workflow-cps">
    <script>%s</script>
    <sandbox>true</sandbox>
  </definition>
</flow-definition>`, script)
}

// waitForBuild resolves a queue item to its build and waits until the build is finished.
func waitForBuild(t *testing.T, ctx context.Context, j *gojenkins.Jenkins, job *gojenkins.Job, queueID int64) *gojenkins.Build {
	t.Helper()
	build, err := j.GetBuildFromQueueID(ctx, job, queueID)
	require.NoError(t, err)
	for build.IsRunning(ctx) {
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for build to finish")
		case <-time.After(time.Second):
		}
	}
	_, err = build.Poll(ctx)
	require.NoError(t, err)
	return build
}

func TestServer(t *testing.T) {
	ctx, j := newClient(t)

	assert.NotEmpty(t, j.Version)
	_, err := j.Info(ctx)
	require.NoError(t, err)

	plugin, err := j.HasPlugin(ctx, "cloudbees-folder")
	require.NoError(t, err)
	assert.NotNil(t, plugin)
}

func TestFreestyleJobLifecycle(t *testing.T) {
	ctx, j := newClient(t)
	name := uniqueName("e2e-freestyle")

	job, err := j.CreateJob(ctx, freestyleConfig("created by e2e", `echo "greeting=$GREETING"`), name)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), name) })
	assert.Equal(t, name, job.GetName())
	assert.Equal(t, "created by e2e", job.GetDescription())

	params, err := job.GetParameters(ctx)
	require.NoError(t, err)
	require.Len(t, params, 1)
	assert.Equal(t, "GREETING", params[0].Name)

	queueID, err := j.BuildJob(ctx, name, map[string]string{"GREETING": "from-e2e"})
	require.NoError(t, err)
	build := waitForBuild(t, ctx, j, job, queueID)
	assert.Equal(t, "SUCCESS", build.GetResult())
	assert.Contains(t, build.GetConsoleOutput(ctx), "greeting=from-e2e")

	require.NoError(t, job.UpdateConfig(ctx, freestyleConfig("updated by e2e", "true")))
	config, err := job.GetConfig(ctx)
	require.NoError(t, err)
	assert.Contains(t, config, "updated by e2e")

	ok, err := j.DeleteJob(ctx, name)
	require.NoError(t, err)
	assert.True(t, ok)
	_, err = j.GetJob(ctx, name)
	assert.Error(t, err)
}

func TestNonASCIIJobConfig(t *testing.T) {
	ctx, j := newClient(t)
	name := uniqueName("e2e-utf8")
	description := "中文 日本語 Olá ñ"

	job, err := j.CreateJob(ctx, freestyleConfig("initial", "true"), name)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), name) })

	require.NoError(t, job.UpdateConfig(ctx, freestyleConfig(description, "true")))
	config, err := job.GetConfig(ctx)
	require.NoError(t, err)
	assert.Contains(t, config, description)
}

func TestFoldersAndRecursiveListing(t *testing.T) {
	ctx, j := newClient(t)
	parent := uniqueName("e2e-parent")
	child := "child"

	_, err := j.CreateFolder(ctx, parent)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), parent) })
	_, err = j.CreateFolder(ctx, child, parent)
	require.NoError(t, err)

	jobName := "nested-job"
	job, err := j.CreateJobInFolder(ctx, freestyleConfig("nested", "echo nested"), jobName, parent, child)
	require.NoError(t, err)
	assert.Equal(t, jobName, job.GetName())

	got, err := j.GetJob(ctx, jobName, parent, child)
	require.NoError(t, err)
	assert.Equal(t, jobName, got.GetName())

	queueID, err := j.BuildJobInFolder(ctx, jobName, nil, parent, child)
	require.NoError(t, err)
	build := waitForBuild(t, ctx, j, got, queueID)
	assert.Equal(t, "SUCCESS", build.GetResult())

	recursive, err := j.GetAllJobNamesRecursive(ctx)
	require.NoError(t, err)
	var fullNames []string
	for _, r := range recursive {
		fullNames = append(fullNames, r.FullName)
	}
	assert.Contains(t, fullNames, strings.Join([]string{parent, child, jobName}, "/"))

	topLevel, err := j.GetAllJobNames(ctx)
	require.NoError(t, err)
	for _, r := range topLevel {
		assert.NotEqual(t, jobName, r.Name, "GetAllJobNames must not descend into folders")
	}
}

func TestQueueItemCancelledDoesNotHang(t *testing.T) {
	ctx, j := newClient(t)
	name := uniqueName("e2e-cancel")
	job, err := j.CreateJob(ctx, freestyleConfig("cancel", "true"), name)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), name) })

	// A new build waits out the quiet period in the queue, which leaves time to cancel it.
	queueID, err := j.BuildJob(ctx, name, nil)
	require.NoError(t, err)
	queue, err := j.GetQueue(ctx)
	require.NoError(t, err)
	cancelled, err := queue.CancelTask(ctx, queueID)
	require.NoError(t, err)
	require.True(t, cancelled)

	waitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	build, err := j.GetBuildFromQueueID(waitCtx, job, queueID)
	assert.Nil(t, build)
	assert.Error(t, err)
	assert.NotErrorIs(t, err, context.DeadlineExceeded, "must fail fast instead of waiting for the context")
}

func TestViews(t *testing.T) {
	ctx, j := newClient(t)
	jobName := uniqueName("e2e-view-job")
	viewName := uniqueName("e2e-view")

	_, err := j.CreateJob(ctx, freestyleConfig("view job", "true"), jobName)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), jobName) })

	view, err := j.CreateView(ctx, viewName, gojenkins.LIST_VIEW)
	require.NoError(t, err)
	t.Cleanup(func() { _ = j.DeleteView(context.Background(), viewName) })

	added, err := view.AddJob(ctx, jobName)
	require.NoError(t, err)
	assert.True(t, added)

	got, err := j.GetView(ctx, viewName)
	require.NoError(t, err)
	var names []string
	for _, job := range got.GetJobs() {
		names = append(names, job.Name)
	}
	assert.Contains(t, names, jobName)

	require.NoError(t, j.DeleteView(ctx, viewName))
	_, err = j.GetView(ctx, viewName)
	assert.Error(t, err)
}

func TestNodes(t *testing.T) {
	ctx, j := newClient(t)
	name := uniqueName("e2e-node")

	node, err := j.CreateNode(ctx, name, 1, "e2e node", "/tmp/"+name, "e2e", map[string]string{"method": "JNLPLauncher"})
	require.NoError(t, err)
	assert.Equal(t, name, node.GetName())

	got, err := j.GetNode(ctx, name)
	require.NoError(t, err)
	assert.Equal(t, name, got.GetName())

	deleted, err := j.DeleteNode(ctx, name)
	require.NoError(t, err)
	assert.True(t, deleted)
}

func TestCredentialsAndDomains(t *testing.T) {
	ctx, j := newClient(t)
	cm := gojenkins.CredentialsManager{J: j}
	id := uniqueName("e2e-cred")
	domainName := uniqueName("e2edomain")

	cred := gojenkins.UsernameCredentials{ID: id, Scope: "GLOBAL", Username: "user", Password: "secret", Description: "e2e"}
	require.NoError(t, cm.Add(ctx, "_", cred))
	t.Cleanup(func() { _ = cm.Delete(context.Background(), "_", id) })

	ids, err := cm.List(ctx, "_")
	require.NoError(t, err)
	assert.Contains(t, ids, id)

	var fetched gojenkins.UsernameCredentials
	require.NoError(t, cm.GetSingle(ctx, "_", id, &fetched))
	assert.Equal(t, "user", fetched.Username)

	updated := cred
	updated.Description = "updated by e2e"
	require.NoError(t, cm.Update(ctx, "_", id, updated))
	require.NoError(t, cm.GetSingle(ctx, "_", id, &fetched))
	assert.Equal(t, "updated by e2e", fetched.Description)

	require.NoError(t, cm.Delete(ctx, "_", id))
	ids, err = cm.List(ctx, "_")
	require.NoError(t, err)
	assert.NotContains(t, ids, id)

	require.NoError(t, cm.CreateDomain(ctx, gojenkins.CredentialsDomain{Name: domainName, Description: "e2e"}))
	domains, err := cm.ListDomains(ctx)
	require.NoError(t, err)
	assert.Contains(t, domains, "_")
	assert.Contains(t, domains, domainName)
}

func TestPipelineRunAndArtifacts(t *testing.T) {
	ctx, j := newClient(t)
	name := uniqueName("e2e-pipeline")
	script := `node { writeFile file: 'out.txt', text: 'artifact-content'; archiveArtifacts artifacts: 'out.txt', fingerprint: true }`

	job, err := j.CreateJob(ctx, pipelineConfig(script), name)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), name) })

	queueID, err := j.BuildJob(ctx, name, nil)
	require.NoError(t, err)
	build := waitForBuild(t, ctx, j, job, queueID)
	require.Equal(t, "SUCCESS", build.GetResult(), build.GetConsoleOutput(ctx))

	artifacts := build.GetArtifacts()
	require.Len(t, artifacts, 1)
	dir := t.TempDir()
	saved, err := artifacts[0].SaveToDir(ctx, dir)
	require.NoError(t, err)
	assert.True(t, saved)
	data, err := os.ReadFile(filepath.Join(dir, "out.txt"))
	require.NoError(t, err)
	assert.Equal(t, "artifact-content", string(data))

	runs, err := job.GetPipelineRuns(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, runs)
	pipelineArtifacts, err := runs[0].GetArtifacts(ctx)
	require.NoError(t, err)
	require.Len(t, pipelineArtifacts, 1)
	assert.Equal(t, "out.txt", pipelineArtifacts[0].Name)
}

func TestUsers(t *testing.T) {
	ctx, j := newClient(t)
	userName := uniqueName("e2euser")

	user, err := j.CreateUser(ctx, userName, "Passw0rd!", "E2E User", userName+"@example.com")
	require.NoError(t, err)
	t.Cleanup(func() { _ = user.Delete() })

	got, err := j.GetUser(ctx, userName)
	require.NoError(t, err)
	assert.Equal(t, userName, got.UserName)
}

// waitForPlugin polls until check accepts the state of the named plugin (nil if not installed).
func waitForPlugin(t *testing.T, ctx context.Context, j *gojenkins.Jenkins, name string, check func(*gojenkins.Plugin) bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		// Errors are expected while Jenkins restarts.
		if plugin, err := j.HasPlugin(ctx, name); err == nil && check(plugin) {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for plugin %s", name)
		case <-time.After(2 * time.Second):
		}
	}
	t.Fatalf("plugin %s did not reach the expected state", name)
}

const e2ePlugin = "timestamper"

func TestPluginInstallAndUninstall(t *testing.T) {
	ctx, j := newClient(t)

	require.NoError(t, j.InstallPlugin(ctx, e2ePlugin, "latest"))
	waitForPlugin(t, ctx, j, e2ePlugin, func(p *gojenkins.Plugin) bool { return p != nil && p.Active })

	require.NoError(t, j.UninstallPlugin(ctx, e2ePlugin))
	waitForPlugin(t, ctx, j, e2ePlugin, func(p *gojenkins.Plugin) bool { return p != nil && p.Deleted })
}

// startInputPipeline starts a pipeline paused at an input step and waits until Jenkins reports it.
func startInputPipeline(t *testing.T, ctx context.Context, j *gojenkins.Jenkins, name string) (*gojenkins.Job, *gojenkins.Build, *gojenkins.PipelineRun) {
	t.Helper()
	job, err := j.CreateJob(ctx, pipelineConfig(`node { input message: 'Continue?' }; echo 'after input'`), name)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), name) })

	queueID, err := j.BuildJob(ctx, name, nil)
	require.NoError(t, err)
	build, err := j.GetBuildFromQueueID(ctx, job, queueID)
	require.NoError(t, err)

	for {
		runs, err := job.GetPipelineRuns(ctx)
		require.NoError(t, err)
		if len(runs) > 0 {
			actions, err := runs[0].GetPendingInputActions(ctx)
			require.NoError(t, err)
			if len(actions) > 0 {
				assert.Equal(t, "Continue?", actions[0].Message)
				return job, build, &runs[0]
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for the pending input action")
		case <-time.After(time.Second):
		}
	}
}

func waitUntilFinished(t *testing.T, ctx context.Context, build *gojenkins.Build) {
	t.Helper()
	for build.IsRunning(ctx) {
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for build to finish")
		case <-time.After(time.Second):
		}
	}
	_, err := build.Poll(ctx)
	require.NoError(t, err)
}

func TestPipelineInputProceed(t *testing.T) {
	ctx, j := newClient(t)
	_, build, run := startInputPipeline(t, ctx, j, uniqueName("e2e-input-proceed"))

	ok, err := run.ProceedInput(ctx)
	require.NoError(t, err)
	assert.True(t, ok)

	waitUntilFinished(t, ctx, build)
	assert.Equal(t, "SUCCESS", build.GetResult())
	assert.Contains(t, build.GetConsoleOutput(ctx), "after input")

	// Nothing is pending any more: must report that instead of failing.
	ok, err = run.ProceedInput(ctx)
	assert.NoError(t, err)
	assert.False(t, ok)
}

func TestPipelineInputAbort(t *testing.T) {
	ctx, j := newClient(t)
	_, build, run := startInputPipeline(t, ctx, j, uniqueName("e2e-input-abort"))

	ok, err := run.AbortInput(ctx)
	require.NoError(t, err)
	assert.True(t, ok)

	waitUntilFinished(t, ctx, build)
	assert.Equal(t, "ABORTED", build.GetResult())

	ok, err = run.AbortInput(ctx)
	assert.NoError(t, err)
	assert.False(t, ok)
}

func TestExecuteScript(t *testing.T) {
	ctx, j := newClient(t)

	output, err := j.ExecuteScript(ctx, `println("hello " + (1 + 2))`)
	require.NoError(t, err)
	assert.Equal(t, "hello 3", strings.TrimSpace(output))

	// Non-ASCII and form-special characters must survive the form encoding.
	output, err = j.ExecuteScript(ctx, `println("a&b=c+d Olá 中文")`)
	require.NoError(t, err)
	assert.Equal(t, "a&b=c+d Olá 中文", strings.TrimSpace(output))

	// The script console can change server state, e.g. create a job.
	name := uniqueName("e2e-groovy")
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), name) })
	_, err = j.ExecuteScript(ctx, fmt.Sprintf(`Jenkins.instance.createProject(hudson.model.FreeStyleProject, %q)`, name))
	require.NoError(t, err)
	_, err = j.GetJob(ctx, name)
	assert.NoError(t, err)
}

func TestCopyJobWithFolderPaths(t *testing.T) {
	ctx, j := newClient(t)
	src := uniqueName("e2e-copy-src")
	dst := uniqueName("e2e-copy-dst")
	for _, f := range []string{src, dst} {
		_, err := j.CreateFolder(ctx, f)
		require.NoError(t, err)
		f := f
		t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), f) })
	}
	_, err := j.CreateJobInFolder(ctx, freestyleConfig("copy me", "true"), "original", src)
	require.NoError(t, err)

	// Folder to a different folder.
	copied, err := j.CopyJob(ctx, src+"/original", dst+"/copied")
	require.NoError(t, err)
	assert.Equal(t, "copied", copied.GetName())
	got, err := j.GetJob(ctx, "copied", dst)
	require.NoError(t, err)
	assert.Equal(t, "copy me", got.GetDescription())

	// Folder to the root.
	rootCopy := uniqueName("e2e-copy-root")
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), rootCopy) })
	_, err = j.CopyJob(ctx, src+"/original", rootCopy)
	require.NoError(t, err)
	_, err = j.GetJob(ctx, rootCopy)
	assert.NoError(t, err)

	// Root to a folder.
	rootJob := uniqueName("e2e-copy-rootjob")
	_, err = j.CreateJob(ctx, freestyleConfig("root job", "true"), rootJob)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = j.DeleteJob(context.Background(), rootJob) })
	_, err = j.CopyJob(ctx, rootJob, src+"/from-root")
	require.NoError(t, err)
	_, err = j.GetJob(ctx, "from-root", src)
	assert.NoError(t, err)
}

// TestZSafeRestart must stay the last test: it restarts Jenkins, which also applies the plugin
// uninstall scheduled by TestPluginInstallAndUninstall, proving the restart really happened.
func TestZSafeRestart(t *testing.T) {
	ctx, j := newClient(t)

	require.NoError(t, j.SafeRestart(ctx))
	waitForPlugin(t, ctx, j, e2ePlugin, func(p *gojenkins.Plugin) bool { return p == nil })

	_, err := j.Init(ctx)
	require.NoError(t, err, "Jenkins must be back after the restart")
}
