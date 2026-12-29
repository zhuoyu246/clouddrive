pipeline {
  agent any
  parameters {
    string(name: 'REVISION', defaultValue: 'main', description: 'Git revision')
  }
  environment {
    HARBOR_HOST = 'harbor.example.com'
    IMAGE_PREFIX = 'harbor.example.com/clouddrive'
  }
  stages {
    stage('Checkout') {
      steps {
        checkout scm
        sh 'git checkout --detach "$REVISION"'
        script { env.IMAGE_TAG = sh(script: 'git rev-parse HEAD', returnStdout: true).trim() }
        sh 'rm -f .deployed-services'
      }
    }
    stage('Verify') {
      steps {
        sh 'go test ./... && go vet ./...'
      }
    }
    stage('Build and scan') {
      steps {
        sh '''
          set -eu
          for service in gateway account upload download transfer database; do
            docker build --build-arg SERVICE="$service" -t "$IMAGE_PREFIX/$service:$IMAGE_TAG" .
            trivy image --exit-code 1 --severity HIGH,CRITICAL "$IMAGE_PREFIX/$service:$IMAGE_TAG"
          done
        '''
      }
    }
    stage('Push') {
      steps {
        withCredentials([usernamePassword(credentialsId: 'harbor', usernameVariable: 'HARBOR_USER', passwordVariable: 'HARBOR_PASSWORD')]) {
          sh '''
            set +x
            set -eu
            trap 'docker logout "$HARBOR_HOST" >/dev/null 2>&1 || true' EXIT
            printf '%s' "$HARBOR_PASSWORD" | docker login "$HARBOR_HOST" -u "$HARBOR_USER" --password-stdin
            for service in gateway account upload download transfer database; do
              docker push "$IMAGE_PREFIX/$service:$IMAGE_TAG"
            done
          '''
        }
      }
    }
    stage('Approve deployment') {
      steps {
        input message: 'Deploy verified images to clouddrive?', ok: 'Deploy'
      }
    }
    stage('Deploy') {
      steps {
        withCredentials([file(credentialsId: 'kubeconfig', variable: 'KUBECONFIG')]) {
          sh '''
            set -eu
            for service in gateway account upload download transfer database; do
              kubectl -n clouddrive set image deployment/"$service" "$service=$IMAGE_PREFIX/$service:$IMAGE_TAG"
              echo "$service" >> .deployed-services
            done
            for service in gateway account upload download transfer database; do
              kubectl -n clouddrive rollout status deployment/"$service" --timeout=180s
            done
          '''
        }
      }
    }
  }
  post {
    failure {
      script {
        if (fileExists('.deployed-services')) {
          withCredentials([file(credentialsId: 'kubeconfig', variable: 'KUBECONFIG')]) {
            sh '''
              while read -r service; do
                kubectl -n clouddrive rollout undo deployment/"$service" || true
              done < .deployed-services
            '''
          }
        }
      }
    }
  }
}

