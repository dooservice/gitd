# Security policy

gitd handles the credentials that read and push Dooservice customers' private repositories:
each one lives in its memory for one request and is never written down. We treat every
report seriously.

## Reporting a vulnerability

Do not open a public issue. Report it privately through GitHub:
[**Report a vulnerability**](https://github.com/dooservice/gitd/security/advisories/new),
in the *Security* tab of this repository, or by email to
[security@dooservice.sh](mailto:security@dooservice.sh) with «Security» in the
subject.

Include the version (`gitd --version`), what an attacker can do and from where (the
socket, a repository's contents, a submodule URL), and how to reproduce it.

We answer within **3 working days**, keep you informed while we fix it, and publish an
advisory once the fix is out, crediting you if you want. Please give us up to **90 days**
before disclosing.

## Scope

In scope: this service, its socket API, its command line and how it handles credentials,
URLs and repository contents — in particular anything that lets a workspace obtain a
credential, make gitd write outside its roots, or publish where it should not. Out of
scope: vulnerabilities in git itself; report those to the git project.

Only the latest release gets fixes.
