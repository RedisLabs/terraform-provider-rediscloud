Terraform Provider Redis Cloud
==================

The Redis Enterprise Cloud Terraform provider is a plugin for Terraform that allows Redis Enterprise Cloud customers to manage the full 
lifecycle of their subscriptions and related Redis databases.

Requirements
------------

-	[Terraform](https://www.terraform.io/downloads.html) >= 1.11.1
-	[Go](https://golang.org/doc/install) >= 1.25

Agent Memory requires Terraform 1.11.1 or later for write-only model credentials,
including ephemeral sensitive inputs. Terraform 1.11.0 introduced write-only
arguments but has a serialization bug when ephemeral and sensitive marks are
combined, fixed in [Terraform 1.11.1](https://github.com/hashicorp/terraform/blob/v1.11.1/CHANGELOG.md).
The Nix development environment and CI remain pinned to Terraform 1.16.7.

Quick Starts
------------

- [Using the provider](https://registry.terraform.io/providers/RedisLabs/rediscloud/latest/docs)

To use the Redis Enterprise Cloud Terraform provider you will need to set the following environment variables, 
and these are created through the Redis Enterprise Cloud console under the settings menu.

- `REDISCLOUD_ACCESS_KEY` - Account Cloud API Access Key
- `REDISCLOUD_SECRET_KEY` - Individual user Cloud API Secret Key


Developing the Provider
-----------------------

If you wish to work on the provider, you'll first need [Go](http://www.golang.org) installed on your machine (see [Requirements](#requirements) above).
You will also need to create or have access to a [Redis Cloud Enterprise](https://redislabs.com/redis-enterprise-cloud/overview) account.

Development Environment
-----------------------

The repo ships a [Nix flake](flake.nix) that pins the toolchain (Go, `golangci-lint`, `gotools`, GNU `make`, Terraform) so local development matches CI. Combined with [direnv](https://direnv.net/), your shell automatically enters that environment when you `cd` into the repo.

Setup:

1. Install Nix with flakes enabled — the [Determinate Nix Installer](https://determinate.systems/nix-installer/) is the easiest option; the [official Nix installer](https://nixos.org/download/) works too but requires [enabling flakes manually](https://nixos.wiki/wiki/Flakes#Enable_flakes_permanently_in_NixOS).
2. Install [direnv](https://direnv.net/docs/installation.html) and hook it into your shell.
3. Install [nix-direnv](https://github.com/nix-community/nix-direnv) so direnv can load the flake's dev shell.
4. From the repo root, activate the environment:
   ```shell
   direnv allow
   ```

Every subsequent `cd` into the repo brings up a shell with the pinned toolchain on `PATH`. Run `make` to execute the same checks CI runs.

Building the Provider
---------------------

1. Clone the repository
2. Enter the repository directory
3. Build the provider using the `make build` command: 
```sh
$ make build
```

The `make build` command will build a local provider binary into a `bin` directory at the root of the repository.

Installing the Provider
-----------------------

After the provider has been built locally it must be placed in the user plugins directory so it can be discovered by the 
Terraform CLI.  The default user plugins directory root is `~/.terraform.d/plugins`.  

Use the following make command to install the provider locally.
```sh
$ make install-local
```

The provider will now be installed in the following location ready to be used by Terraform
```
~/.terraform.d/plugins
└── registry.terraform.io
    └── RedisLabs
        └── rediscloud
            └── 99.99.99
                └── <OS>_<ARCH>
                    └── terraform-provider-rediscloud_v99.99.99
```

The provider binary is built using a version number of `99.99.99` and this will allow Terraform to use the locally 
built provider over a released version.

The terraform provider is installed and can now be discovered by Terraform through the following HCL block.

```hcl-terraform
terraform {
  required_providers {
    rediscloud = {
      source = "RedisLabs/rediscloud"
    }
  }
  required_version = ">= 1.11.1"
}
``` 

The following is an example of using the `rediscloud_regions` data-source to discover a list of supported regions.  It can be 
used to verify that the provider is set up and installed correctly without incurring the cost of subscriptions and databases.

```hcl-terraform
data "rediscloud_regions" "example" {
}

output "all_regions" {
  value = data.rediscloud_regions.example.regions
}
```

Testing the Provider
--------------------

In order to run the full suite of Acceptance tests, run `make testacc`.

*Note:* Acceptance tests create real resources, and often cost money to run.

```sh
$ make testacc
```

In order to run an individual acceptance test, set the `TEST_PATTERN` variable to a regular expression.
The following example uses a regular expression matching a single test called 'TestAccResourceRedisCloudSubscription_createWithDatabase'.

```sh
$ make testacc TEST_PATTERN='TestAccResourceRedisCloudSubscription_createWithDatabase'
```

In order to run the tests with extra debugging context, prefix the make command with TF_LOG (see the [terraform documentation](https://www.terraform.io/docs/internals/debugging.html) for details).
```sh
$ TF_LOG=trace make testacc
```

By default, the tests run with a parallelism of 6. This can be reduced if some tests are failing due to network-related 
issues, or increased if possible, to reduce the running time of the tests. Prefix the make command with TEST_PARALLELISM, 
as in the following example, to configure this.
```sh
$ TEST_PARALLELISM=2 make testacc
```

Acceptance tests run in CI based on the PR's target branch:

- PRs targeting `main` or `develop` run the broader acceptance-test suite via `Terraform Provider Checks - main branch`.
- PRs targeting `release/*` run the smoke-focused tests via `Terraform Provider Checks - PR workflow`, subject to its existing draft, changed-file, and `skip-tests` gates.

These provider test workflows no longer run on pushes. The broader suite can also be run manually using `workflow_dispatch`.

Callers of `.github/workflows/testacc.yml` can set `with.env` to select the GitHub
Environment in the private account-provisioning repository. It defaults to
`staging`, and the same value is forwarded to account creation and deletion.
The public test job continues using `integration-tests` for its own secrets.

Functionality that requires additional setup or environment variables can be executed using the following flags.

| Flag        | Description                                       |
|-------------|---------------------------------------------------|
| `-tls`      | Allows execution of TLS based acceptance tests    |
| `-contract` | Allows execution of contract payment method tests |

Adding Dependencies
-------------------

This provider uses [Go modules](https://github.com/golang/go/wiki/Modules).
Please see the Go documentation for the most up-to-date information about using Go modules.

To add a new dependency `github.com/author/dependency` to your Terraform provider:

```
go get github.com/author/dependency
go mod tidy
```

Then commit the changes to `go.mod` and `go.sum`.

Releasing the Provider
----------------------

Releases are automated. See [RELEASE_PROCESS.md](./RELEASE_PROCESS.md) for the full process. Crossplane and Pulumi follow that release on the next morning: [docs/design/downstream-provider-releases.md](docs/design/downstream-provider-releases.md).

Glossary
--------

Repository terms are in [GLOSSARY.md](./GLOSSARY.md).
