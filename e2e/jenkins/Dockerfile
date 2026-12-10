# Jenkins used by the end-to-end tests: pre-configured (admin/admin, CSRF crumb enabled),
# no setup wizard, and with the plugins the library talks to.
ARG JENKINS_TAG=lts-jdk17
FROM jenkins/jenkins:${JENKINS_TAG}

ENV JAVA_OPTS="-Djenkins.install.runSetupWizard=false"
ENV CASC_JENKINS_CONFIG=/usr/local/etc/jenkins-casc/jenkins.yaml

COPY plugins.txt /usr/local/etc/plugins.txt
RUN jenkins-plugin-cli --plugin-file /usr/local/etc/plugins.txt

COPY jenkins.yaml /usr/local/etc/jenkins-casc/jenkins.yaml
