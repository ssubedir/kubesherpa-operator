# kubesherpa

<div align="center">
  <img src="asset/logo.png" alt="KubeSherpa Logo" width="200" />
</div>

KubeSherpa is a Kubernetes operator that provides secure, time-limited access to PostgreSQL and MySQL databases. It automates the creation of temporary database users and credentials, enforces TTL-based access policies, and deploys bastion pods for authorized connections.

## Architecture

```mermaid
graph TB
    subgraph Kubernetes Cluster
        User[User] --> KS[KubeSherpa CRD]
        User --> EXP[Expedition CRD]
        
        KS --> KC[KubeSherpa Controller]
        EXP --> EC[Expedition Controller]
        EXP --> KC
        
        KC --> DB[(PostgreSQL/MySQL Database)]
        KC --> SEC[Secret: DB Credentials]
        
        SEC --> EC
        EC --> POD[Bastion Pod]
        POD --> DB
    end
    
    style KC fill:#e1f5ff
    style EC fill:#fff4e1
    style DB fill:#ffe1e1
    style POD fill:#f3e5f5
```

## Description

KubeSherpa manages temporary database access through two custom resources:

- **KubeSherpa**: A singleton resource that configures the database connection, admin credentials, and access policies (max duration, allowed namespaces)
- **Expedition**: Requests time-limited access to a database, which triggers the creation of a temporary database user with credentials stored in a Kubernetes Secret, along with a bastion pod for database connections

The operator automatically provisions database users, monitors TTL enforcement, and cleans up credentials when Expeditions expire or are deleted. This is ideal for debugging sessions, temporary access grants, and development workflows without exposing long-lived credentials.

### Supported Databases

KubeSherpa supports the following database types:

- **PostgreSQL**: Full support including TLS, user expiration, and privilege management
- **MySQL**: Support including TLS configuration and privilege management
  - Note: MySQL does not support automatic user expiration; users are managed via Expedition TTL
  - Requires explicit `dbName` specification in KubeSherpa configuration

## Getting Started

### Prerequisites
- go version v1.24.0+
- docker version 17.03+.
- kubectl version v1.11.3+.
- Access to a Kubernetes v1.11.3+ cluster.

### To Deploy on the cluster
**Build and push your image to the location specified by `IMG`:**

```sh
make docker-build docker-push IMG=<some-registry>/kubesherpa:tag
```

**NOTE:** This image ought to be published in the personal registry you specified.
And it is required to have access to pull the image from the working environment.
Make sure you have the proper permission to the registry if the above commands don’t work.

**Install the CRDs into the cluster:**

```sh
make install
```

**Deploy the Manager to the cluster with the image specified by `IMG`:**

```sh
make deploy IMG=<some-registry>/kubesherpa:tag
```

> **NOTE**: If you encounter RBAC errors, you may need to grant yourself cluster-admin
privileges or be logged in as admin.

**Create instances of your solution**
You can apply the samples (examples) from the config/sample:

```sh
kubectl apply -k config/samples/
```

>**NOTE**: Ensure that the samples has default values to test it out.

### To Uninstall
**Delete the instances (CRs) from the cluster:**

```sh
kubectl delete -k config/samples/
```

**Delete the APIs(CRDs) from the cluster:**

```sh
make uninstall
```

**UnDeploy the controller from the cluster:**

```sh
make undeploy
```

## Project Distribution

Following the options to release and provide this solution to the users.

### By providing a bundle with all YAML files

1. Build the installer for the image built and published in the registry:

```sh
make build-installer IMG=<some-registry>/kubesherpa:tag
```

**NOTE:** The makefile target mentioned above generates an 'install.yaml'
file in the dist directory. This file contains all the resources built
with Kustomize, which are necessary to install this project without its
dependencies.

2. Using the installer

Users can just run 'kubectl apply -f <URL for YAML BUNDLE>' to install
the project, i.e.:

```sh
kubectl apply -f https://raw.githubusercontent.com/<org>/kubesherpa/<tag or branch>/dist/install.yaml
```

### By providing a Helm Chart

1. Build the chart using the optional helm plugin

```sh
operator-sdk edit --plugins=helm/v1-alpha
```

2. See that a chart was generated under 'dist/chart', and users
can obtain this solution from there.

**NOTE:** If you change the project, you need to update the Helm Chart
using the same command above to sync the latest changes. Furthermore,
if you create webhooks, you need to use the above command with
the '--force' flag and manually ensure that any custom configuration
previously added to 'dist/chart/values.yaml' or 'dist/chart/manager/manager.yaml'
is manually re-applied afterwards.

## Contributing

We welcome contributions! Please follow these guidelines:

1. **Fork** the repository and create a feature branch
2. **Test** your changes with `make test` and `make e2e-test`
3. **Commit** with clear, descriptive messages following conventional commits
4. **Push** to your fork and submit a pull request

Before contributing, please:
- Ensure all tests pass (`make test`)
- Follow the existing code style
- Update documentation as needed
- Add tests for new features

For significant changes, please open an issue first to discuss.

**NOTE:** Run `make help` for more information on all potential `make` targets

More information can be found via the [Kubebuilder Documentation](https://book.kubebuilder.io/introduction.html)

## License

Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.

