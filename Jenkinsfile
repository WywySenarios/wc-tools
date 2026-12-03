pipeline {
  // Placeholder: the control repo is building the Go agents. Replace 'go' with
  // the final Go agent label once it exists.
  agent { label 'go' }

  options {
    disableConcurrentBuilds()
    buildDiscarder(logRotator(numToKeepStr: '30'))
  }

  stages {
    stage('betterleaks') {
      agent { label 'betterleaks' }
      steps {
        withChecks('betterleaks') {
          sh 'betterleaks git . --redact --no-banner --verbose'
        }
      }
    }

    stage('test') {
      steps {
        withChecks('test') {
          sh './scripts/tests/shell_parse'
          sh './scripts/tests/manifest_check'
          sh './scripts/tests/yaml_parse'
          sh './scripts/tests/go_test'
        }
      }
    }
  }

  post {
    always {
      cleanWs()
    }
  }
}
