---
title: CLI
description: Konfidence command-line interface reference and command documentation.
outline: [2, 3]
editLink: true
lastUpdated: true
---

## kden

Kden CLI tool for working with Konfidence

### Synopsis

Kden is an extensible command-line interface tool with Go & Cobra.

Kden CLI supports developers, DevOps engineers, and release managers working with Konfidence -
a cloud-native continuous delivery and application lifecycle management
framework built on Kubernetes.

Example usage:
  kden version
  kden help

### Options

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
  -h, --help[=true|false]        help for kden
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden artifact](#kden-artifact)  - Manage artifacts
* [kden artifact-deployment](#kden-artifact-deployment)  - Manage artifact deployments
* [kden completion](#kden-completion)  - Generate shell completion scripts
* [kden config](#kden-config)  - Manage the CLI's configuration
* [kden landscape](#kden-landscape)  - Manage landscapes
* [kden login](#kden-login)  - Kden API Login
* [kden logout](#kden-logout)  - Kden API Logout
* [kden project](#kden-project)  - Manage projects
* [kden stage](#kden-stage)  - Manage stages
* [kden vector](#kden-vector)  - Manage vectors
* [kden vector-deployment](#kden-vector-deployment)  - Manage vector deployments
* [kden vector-promotion](#kden-vector-promotion)  - Manage vector promotions
* [kden version](#kden-version)  - Print the kden CLI version


## kden artifact

Manage artifacts

```
kden artifact [flags]
```

### Options

```
  -h, --help[=true|false]   help for artifact
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden artifact alias](#kden-artifact-alias)  - Create or update a mutable alias tag for a component version
* [kden artifact content](#kden-artifact-content)  - Get OCM content of an artifact for a given project id
* [kden artifact push](#kden-artifact-push)  - Push a component version to a registry
* [kden artifact sign](#kden-artifact-sign)  - Sign artifact
* [kden artifact validate](#kden-artifact-validate)  - Validate artifacts against predefined JSON schema.


## kden artifact alias

Create or update a mutable alias tag for a component version

### Synopsis

Create or update a mutable alias tag pointing to an existing component version.

    kden artifact alias registry.example.com//konfidence.io/payment-hub:1.0.0 edge

```
kden artifact alias <source-ref> <alias> [flags]
```

### Options

```
  -h, --help[=true|false]   help for alias
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden artifact](#kden-artifact)  - Manage artifacts


## kden artifact content

Get OCM content of an artifact for a given project id

### Synopsis

Retrieve and display the OCM content of an artifact for a given project id.

```
kden artifact content [flags]
```

### Options

```
  -h, --help[=true|false]   help for content
  -p, --projectId string    The ID of the project the artifact belongs to (required)
      --ref string          The OCM ref of the artifact to retrieve content for (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden artifact](#kden-artifact)  - Manage artifacts


## kden artifact push

Push a component version to a registry

```
kden artifact push [flags]
```

### Options

```
  -f, --file string         --file=<path>
  -h, --help[=true|false]   help for push
  -r, --registry string     --registry=docker.io/<subpath>
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden artifact](#kden-artifact)  - Manage artifacts


## kden artifact sign

Sign artifact

### Synopsis

Sign an artifact with a signer specification.

```
kden artifact sign [flags]
```

### Options

```
      --dry-run[=true|false]                If enabled, the signature will not be persisted
      --hash-algorithm string               Hash algorithm to use. Supported values are: SHA-512, SHA-256 (default "SHA-256")
  -h, --help[=true|false]                   help for sign
      --normalization-algorithm string      Normalization algorithm to use (default "jsonNormalisation/v4alpha1")
      --overwrite-signatures[=true|false]   Overwrite if a signature with the same name exists
      --signature-name string               Name of the signature to use (default "default")
      --signer-spec string                  Path to signer specification file
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden artifact](#kden-artifact)  - Manage artifacts


## kden artifact validate

Validate artifacts against predefined JSON schema.

```
kden artifact validate [flags]
```

### Options

```
      --files strings       comma-separated list of artifact path files to validate
  -h, --help[=true|false]   help for validate
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden artifact](#kden-artifact)  - Manage artifacts


## kden artifact-deployment

Manage artifact deployments

```
kden artifact-deployment [flags]
```

### Options

```
  -h, --help[=true|false]   help for artifact-deployment
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden artifact-deployment list](#kden-artifact-deployment-list)  - List artifact deployments for a given project id


## kden artifact-deployment list

List artifact deployments for a given project id

### Synopsis

Retrieve and display all artifact deployments for a given project id.

```
kden artifact-deployment list [flags]
```

### Options

```
  -h, --help[=true|false]           help for list
  -l, --landscapeId string          The ID of the landscape the artifact deployments belong to
  -p, --projectId string            The ID of the project the artifact deployments belong to (required)
  -d, --vectorDeploymentId string   The ID of the vector deployment the artifact deployments belong to
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden artifact-deployment](#kden-artifact-deployment)  - Manage artifact deployments


## kden completion

Generate shell completion scripts

### Synopsis

Generate shell completion scripts for kden.

To load completions:

Bash:

    source <(kden completion bash)

    # To load completions for each session, execute once:
    # Linux:
    kden completion bash > /etc/bash_completion.d/kden
    # macOS:
    kden completion bash > $(brew --prefix)/etc/bash_completion.d/kden

Zsh:

    # If shell completion is not already enabled, enable it once:
    echo "autoload -U compinit; compinit" >> ~/.zshrc

    # To load completions for each session, execute once:
    kden completion zsh > "${fpath[1]}/_kden"

    # Start a new shell for this setup to take effect.

Fish:

    kden completion fish | source

    # To load completions for each session, execute once:
    kden completion fish > ~/.config/fish/completions/kden.fish

PowerShell:

    kden completion powershell | Out-String | Invoke-Expression

    # To load completions for every new session, run:
    kden completion powershell > kden.ps1
    # and source this file from your PowerShell profile.


```
kden completion [bash|zsh|fish|powershell]
```

### Options

```
  -h, --help[=true|false]   help for completion
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence


## kden config

Manage the CLI's configuration

### Synopsis


The CLI uses a configuration file to store settings and preferences. 

The file is stored in the $XDG_CONFIG_HOME/kden/config.json directory. 
The value of $XDG_CONFIG_HOME depends on the operating system. 
For more information, check the XDG Base Directory documentation: https://specifications.freedesktop.org/basedir/latest/.

```
kden config [flags]
```

### Options

```
  -h, --help[=true|false]   help for config
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden config set](#kden-config-set)  - Set a value for a configuration property.
* [kden config unset](#kden-config-unset)  - Unset a configuration property.


## kden config set

Set a value for a configuration property.

### Synopsis

This command sets a value for a configuration property inside the CLI's configuration file.
The accepted values are:

    'api-endpoint' - URL (e.g. https://api.example.com)
    'log-format' - [json text pretty]
    'log-level' - [debug info error]
    'login-timeout' - duration (e.g. 2m, 30s)
    'output' - [json yaml pretty plain]
    'request-timeout' - duration (e.g. 30s, 1m)

Additional information:

The CLI uses a configuration file to store settings and preferences. 

The file is stored in the $XDG_CONFIG_HOME/kden/config.json directory. 
The value of $XDG_CONFIG_HOME depends on the operating system. 
For more information, check the XDG Base Directory documentation: https://specifications.freedesktop.org/basedir/latest/.

```
kden config set <configuration_property> <value> [flags]
```

### Options

```
  -h, --help[=true|false]   help for set
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden config](#kden-config)  - Manage the CLI's configuration


## kden config unset

Unset a configuration property.

### Synopsis

This command unsets a configuration property inside the CLI's configuration file.
The accepted values are: [api-endpoint log-format log-level login-timeout output request-timeout]

Additional information:

The CLI uses a configuration file to store settings and preferences. 

The file is stored in the $XDG_CONFIG_HOME/kden/config.json directory. 
The value of $XDG_CONFIG_HOME depends on the operating system. 
For more information, check the XDG Base Directory documentation: https://specifications.freedesktop.org/basedir/latest/.

```
kden config unset <configuration_property> [flags]
```

### Options

```
  -h, --help[=true|false]   help for unset
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden config](#kden-config)  - Manage the CLI's configuration


## kden landscape

Manage landscapes

```
kden landscape [flags]
```

### Options

```
  -h, --help[=true|false]   help for landscape
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden landscape list](#kden-landscape-list)  - List landscapes for a given project id


## kden landscape list

List landscapes for a given project id

### Synopsis

Retrieve and display all landscapes for a given project id.

```
kden landscape list [flags]
```

### Options

```
  -h, --help[=true|false]   help for list
  -p, --projectId string    The ID of the project the landscapes belong to (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden landscape](#kden-landscape)  - Manage landscapes


## kden login

Kden API Login

### Synopsis

Start the login process for the Kden API.

```
kden login [flags]
```

### Options

```
  -h, --help[=true|false]   help for login
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence


## kden logout

Kden API Logout

### Synopsis

Logs the current user out of the Kden API.

```
kden logout [flags]
```

### Options

```
  -h, --help[=true|false]   help for logout
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence


## kden project

Manage projects

```
kden project [flags]
```

### Options

```
  -h, --help[=true|false]   help for project
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden project list](#kden-project-list)  - List all projects


## kden project list

List all projects

### Synopsis

Retrieve and display a complete list of all projects.

```
kden project list [flags]
```

### Options

```
  -h, --help[=true|false]   help for list
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden project](#kden-project)  - Manage projects


## kden stage

Manage stages

```
kden stage [flags]
```

### Options

```
  -h, --help[=true|false]   help for stage
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden stage list](#kden-stage-list)  - List stages for a given project id


## kden stage list

List stages for a given project id

### Synopsis

Retrieve and display all stages for a given project id.

```
kden stage list [flags]
```

### Options

```
  -h, --help[=true|false]    help for list
  -l, --landscapeId string   The ID of the landscape the stages belong to
  -p, --projectId string     The ID of the project the stages belong to (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden stage](#kden-stage)  - Manage stages


## kden vector

Manage vectors

```
kden vector [flags]
```

### Options

```
  -h, --help[=true|false]   help for vector
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden vector content](#kden-vector-content)  - List OCM content of vectors for a given project id
* [kden vector diff](#kden-vector-diff)  - Show the diff between two vectors for a given project id
* [kden vector push](#kden-vector-push)  - 
* [kden vector sign](#kden-vector-sign)  - Sign vector
* [kden vector validate](#kden-vector-validate)  - Validate a vector against a predefined JSON schema.


## kden vector content

List OCM content of vectors for a given project id

### Synopsis

Retrieve and display the OCM content of one or more vectors for a given project id.

```
kden vector content [flags]
```

### Options

```
  -h, --help[=true|false]   help for content
  -p, --projectId string    The ID of the project the vectors belong to (required)
      --refs strings        The OCM refs of the vectors to retrieve content for (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector](#kden-vector)  - Manage vectors


## kden vector diff

Show the diff between two vectors for a given project id

### Synopsis

Retrieve and display the diff of the OCM content between two vectors for a given project id.

```
kden vector diff [flags]
```

### Options

```
  -h, --help[=true|false]                help for diff
      --include-unchanged[=true|false]   Include unchanged components and config entries in the diff
      --left string                      The OCM ref of the left vector to compare (required)
  -p, --projectId string                 The ID of the project the vectors belong to (required)
      --right string                     The OCM ref of the right vector to compare (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector](#kden-vector)  - Manage vectors


## kden vector push



```
kden vector push [flags]
```

### Options

```
  -a, --alias string        --alias=<alias-name>
  -f, --file string         --file=<path>
  -h, --help[=true|false]   help for push
  -r, --registry string     --registry=docker.io/<subpath>
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector](#kden-vector)  - Manage vectors


## kden vector sign

Sign vector

### Synopsis

Sign a vector with a signer specification.

```
kden vector sign [flags]
```

### Options

```
      --dry-run[=true|false]                If enabled, the signature will not be persisted
      --hash-algorithm string               Hash algorithm to use. Supported values are: SHA-512, SHA-256 (default "SHA-256")
  -h, --help[=true|false]                   help for sign
      --normalization-algorithm string      Normalization algorithm to use (default "jsonNormalisation/v4alpha1")
      --overwrite-signatures[=true|false]   Overwrite if a signature with the same name exists
      --signature-name string               Name of the signature to use (default "default")
      --signer-spec string                  Path to signer specification file
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector](#kden-vector)  - Manage vectors


## kden vector validate

Validate a vector against a predefined JSON schema.

```
kden vector validate [flags]
```

### Options

```
      --files strings       comma-separated list of vector path files to validate
  -h, --help[=true|false]   help for validate
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector](#kden-vector)  - Manage vectors


## kden vector-deployment

Manage vector deployments

```
kden vector-deployment [flags]
```

### Options

```
  -h, --help[=true|false]   help for vector-deployment
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden vector-deployment list](#kden-vector-deployment-list)  - List vector deployments for a given project id


## kden vector-deployment list

List vector deployments for a given project id

### Synopsis

Retrieve and display all vector deployments for a given project id.

```
kden vector-deployment list [flags]
```

### Options

```
  -h, --help[=true|false]    help for list
  -l, --landscapeId string   The ID of the landscape the vector deployments belong to
  -p, --projectId string     The ID of the project the vector deployments belong to (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector-deployment](#kden-vector-deployment)  - Manage vector deployments


## kden vector-promotion

Manage vector promotions

```
kden vector-promotion [flags]
```

### Options

```
  -h, --help[=true|false]   help for vector-promotion
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence
* [kden vector-promotion approve](#kden-vector-promotion-approve)  - Approve a vector promotion for a specific project id
* [kden vector-promotion bypass-gates](#kden-vector-promotion-bypass-gates)  - Bypass the gates of a vector promotion for a specific project id
* [kden vector-promotion get](#kden-vector-promotion-get)  - Get a vector promotion config for a given project id
* [kden vector-promotion list](#kden-vector-promotion-list)  - List vector promotion configs for a given project id
* [kden vector-promotion reject](#kden-vector-promotion-reject)  - Reject a vector promotion for a specific project id
* [kden vector-promotion revoke-approval](#kden-vector-promotion-revoke-approval)  - Revoke the approval of a vector promotion for a specific project id


## kden vector-promotion approve

Approve a vector promotion for a specific project id

### Synopsis

Satisfy the explicit-approval.konfidence.cloud gate of the vector promotion with the given vector promotion id for a specific project id. The promotion must declare that gate.

```
kden vector-promotion approve <vectorPromotionId> [flags]
```

### Options

```
  -h, --help[=true|false]   help for approve
  -p, --projectId string    The ID of the project the vector promotion belongs to (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector-promotion](#kden-vector-promotion)  - Manage vector promotions


## kden vector-promotion bypass-gates

Bypass the gates of a vector promotion for a specific project id

### Synopsis

Let the waiting vector promotion with the given vector promotion id for a specific project id proceed and execute as if all of its gates were satisfied. Only promotions still waiting on their gates can be bypassed. The gate states are kept as reported, and you and the given reason are recorded on the promotion.

```
kden vector-promotion bypass-gates <vectorPromotionId> [flags]
```

### Options

```
  -h, --help[=true|false]   help for bypass-gates
  -p, --projectId string    The ID of the project the vector promotion belongs to (required)
  -r, --reason string       Why the gates are bypassed (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector-promotion](#kden-vector-promotion)  - Manage vector promotions


## kden vector-promotion get

Get a vector promotion config for a given project id

### Synopsis

Retrieve and display a single vector promotion config for a given project id.

```
kden vector-promotion get [flags]
```

### Options

```
  -h, --help[=true|false]                help for get
  -p, --projectId string                 The ID of the project the vector promotions belong to (required)
  -v, --vectorPromotionConfigId string   The ID of the vector promotion configuration (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector-promotion](#kden-vector-promotion)  - Manage vector promotions


## kden vector-promotion list

List vector promotion configs for a given project id

### Synopsis

Retrieve and display all vector promotion configs for a given project id.

```
kden vector-promotion list [flags]
```

### Options

```
  -h, --help[=true|false]   help for list
  -p, --projectId string    The ID of the project the vector promotions belong to (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector-promotion](#kden-vector-promotion)  - Manage vector promotions


## kden vector-promotion reject

Reject a vector promotion for a specific project id

### Synopsis

Terminally reject the waiting vector promotion with the given vector promotion id for a specific project id, so it never executes, regardless of the state of its gates. Only promotions still waiting on their gates can be rejected. The gate states are kept as reported, and you and the given reason are recorded on the promotion.

```
kden vector-promotion reject <vectorPromotionId> [flags]
```

### Options

```
  -h, --help[=true|false]   help for reject
  -p, --projectId string    The ID of the project the vector promotion belongs to (required)
  -r, --reason string       Why the promotion is rejected (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector-promotion](#kden-vector-promotion)  - Manage vector promotions


## kden vector-promotion revoke-approval

Revoke the approval of a vector promotion for a specific project id

### Synopsis

Set the explicit-approval.konfidence.cloud gate of the waiting vector promotion with the given vector promotion id back to Pending.

```
kden vector-promotion revoke-approval <vectorPromotionId> [flags]
```

### Options

```
  -h, --help[=true|false]   help for revoke-approval
  -p, --projectId string    The ID of the project the vector promotion belongs to (required)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --output string            Defines the output format for the application. Supported values are: 'json', 'yaml' and 'pretty' (default: pretty)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden vector-promotion](#kden-vector-promotion)  - Manage vector promotions


## kden version

Print the kden CLI version

### Synopsis

Print the kden CLI version, build metadata and platform.

```
kden version [flags]
```

### Options

```
  -h, --help[=true|false]   help for version
      --output string       Output format. Supported values: 'json', 'yaml', 'pretty' and 'plain' (bare version string)
```

### Options inherited from parent commands

```
      --access-token string      Access token used for bearer authentication. Env: KDEN_ACCESS_TOKEN
      --api-endpoint string      Address of the Konfidence API gateway. Env: KDEN_API_ENDPOINT (default: http://localhost:8090)
      --log-format string        Defines the output format of the application's logs . Supported values are: 'json', 'text' and 'pretty'
      --log-level string         Defines the base log level for the application. Supported values are: 'info', 'debug' and 'error'
      --login-timeout string     Maximum time to wait for browser login. Env: KDEN_LOGIN_TIMEOUT (default: 2m)
      --request-timeout string   Maximum duration for an API request. Env: KDEN_REQUEST_TIMEOUT (default: 30s)
```

### SEE ALSO

* [kden](#kden)  - Kden CLI tool for working with Konfidence


