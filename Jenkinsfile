pipeline {
  agent none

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

    stage('verify') {
      parallel {
        stage('go') {
          agent { label 'go' }
          steps {
            withChecks('go') {
              sh './scripts/tests/shell_parse'
              sh './scripts/tests/go_test'
            }
          }
        }

        stage('yaml') {
          agent { label 'uv' }
          steps {
            withChecks('yaml') {
              sh './scripts/tests/manifest_check'
              sh './scripts/tests/yaml_parse'
            }
          }
        }
      }
    }
  }
}
