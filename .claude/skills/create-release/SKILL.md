---
name: create-release
description: Make a version of go-astaro - tag, written notes, GitHub release with the package and, when asked, the installer image. Use when the user asks for a release, a tag, a new version, or better release notes.
---

# Release of go-astaro

Everything in English. A tag that was pushed is never moved: a mistake gets the next number.
Make the tag, publish and run `iso.yml` only when the user asked for a release in this conversation.

## 1. Before

```bash
gh auth status
git fetch origin --tags && git status -sb       # main, clean, level with origin
LAST=$(git describe --tags --abbrev=0); git log --oneline $LAST..HEAD
gh run list --workflow ci.yml --limit 3         # the last commit must be green
```

If the CI is red or the tree is not clean, stop and say so. For an image, `packaging/iso/snapshot` must have a recent day.

## 2. The number

`v0.MINOR.PATCH` until the first stable version: a new feature raises MINOR, corrections alone raise PATCH. Say which one and why.

## 3. The notes

Read the commits, and the changed `docs/` and `openspec/`, not only the subjects. Write what changes for who runs the
firewall, not what was done in the code. Leave out empty sections. Order:

```markdown
One or two sentences: what this version is about.

## ⚠️ Before you upgrade        <- only when something must be done or known
## ✨ New
## 🔧 Better
## 🐛 Fixed
## 📚 Documentation

## 📦 Install or upgrade
(the block of the last release: download, check the sum, apt install, setup)

## Known limits                 <- what was not tested, or does not work yet

**Full changelog**: https://github.com/jniltinho/go-astaro/compare/LAST...NEXT
```

Never: real addresses or names of a firewall, Sophos material, a claim that nobody tested, an open security flaw.

Keep the file outside the repository, such as `$NOTES`.

## 4. Tag and release

```bash
git tag -a $NEXT -m "Release $NEXT" && git push origin $NEXT
gh release create $NEXT --verify-tag --title "$NEXT - subject in a few words" --notes-file "$NOTES"
```

Publishing starts `release.yml`, which builds the package from the tag and attaches `go-astaro_amd64.deb` and its
`.sha256`. The image runs only when the user asks for it:

```bash
gh workflow run iso.yml -f tag=$NEXT
```

## 5. After

```bash
gh run list --workflow release.yml --limit 1
gh release view $NEXT --json assets --jq '.assets[].name'
```

Download the package into an empty directory, run `sha256sum -c`, and see with `dpkg-deb -f` that its version is the tag's.
Tell the user the link, the files and what is missing. To correct only the notes: `gh release edit $NEXT --notes-file "$NOTES"`.
