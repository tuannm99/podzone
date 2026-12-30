# PZEP-0087: Sign in first, then choose a workspace

## Status

Proposed, 2026-12-30. Touches metap, `tenant-manager`, `platform-ui` and podzone.

## Requirement source

- The owner, 2026-12-30: sign in with email and password or with Google, and choose the workspace after that, not before.
- [SRS-AUTH-001](../01-srs/auth/SRS-AUTH-001-authentication.md), [SRS-ONB-001](../01-srs/onboarding/SRS-ONB-001-workspace-and-store-entry.md)

## Problem

The base address asks for the address of a workspace, and only the workspace asks who one is. A person who forgot that address cannot go on, as
nothing lists their workspaces.

It is so because each workspace keeps its accounts in its own database: a person in three workspaces has three passwords, three second factors, and
three passwords to reset. Before a workspace is known, there is nobody to compare a password with. Google cannot be offered either: each workspace
would have to register at Google by itself.

## Decision

**A person has one account for all of Podzone. A workspace keeps who belongs to it and what they may do.**

| | Today | After |
|---|---|---|
| Password, Google, passkeys, second factor, reset | in each workspace | once, in a new database `accounts` |
| Member, roles, stores, sessions, history | in the workspace | the same |
| Ties the two | – | the id of the account, first found by an email that was proven |

### What a person sees

1. `podzone.example.com` asks for email and password, or "Continue with Google".
2. Then the list of their workspaces, with name and address, and "New workspace". Invitations that wait are on top. With one workspace and no
   invitation it opens at once. The list stays reachable from the menu of a workspace.
3. A click opens the workspace without another question.
4. A link into a workspace, such as one of an order, still works: without a session it goes to the sign-in, and from there back to that page.

Signing up makes an account only. The workspace, with its name and address, is asked for after the email is proven, in the same form as a second
workspace.

### How a workspace gets to know who it is

With OpenID Connect, which metap can already do as the one who asks: it is how a workspace uses the sign-in of its company today.

```mermaid
sequenceDiagram
    participant B as Browser
    participant W as acme.podzone.example.com
    participant A as podzone.example.com (accounts)
    B->>W: opens a page, no session
    W->>B: to accounts, with a state bound to this browser
    B->>A: signed in already? If not: password or Google
    A->>B: back, with a code for acme only, 60 seconds, once
    B->>W: code
    W->>A: code, from server to server
    A->>W: account id, email, proven
    W->>B: session, if this person is a member
```

No own kind of ticket: a link with somebody else's ticket would sign a person in to a foreign account, and the state of OpenID Connect prevents that.

### Parts

| Where | What |
|---|---|
| metap | It becomes able to answer OpenID Connect too: `id_token`, discovery, and a client that belongs to the deployment. Such a client needs no consent, and may return to any address that a workspace has. A connection of the deployment beside those of a workspace, with Google as one kind. A sign-in through it never makes a member |
| `tenant-manager` | A program `accounts`, with its own database. The list of workspaces of a person. A workspace is made for somebody who is signed in |
| `platform-ui` | The sign-in with Google, the list of workspaces, the invitation without a password |
| podzone | The pages at the base address, routes in the edge, the program in compose and Kubernetes |

**Why a program with its own database**, and not the accounts that `tenant-manager` has: those are of the people who run the platform. Everybody who
signs up would be beside them, and metap shows each account the emails of the others there.

**The list of workspaces** is an index of email and workspace in `tenant-manager`. A workspace reports a new or a removed member through a job written
in the same transaction. The index only makes the list: a workspace asks its own members at each sign-in, so a wrong line opens nothing.

## Rules

- **Email and account:** an email counts once it is proven: by the link in a mail, or by Google for `gmail.com` and for the domains of its companies.
  For any other address at Google, a link is sent the first time.
- **Google is known by its `sub`**, not by the email, which can change. An account that has a password is not tied to Google silently: the
  password is asked for once.
- **The first sign-in ties the account to the member** with the same proven email. After that the id counts. Whoever can read these mails could
  already set a new password today.
- **A removed member is out at once**, as today: sessions are in the workspace.
- **A workspace that requires its company's sign-in** keeps that. Choosing it in the list goes to the company.
- **A workspace that requires a second factor** asks for the one of the account. If there is none, it has to be set up first.
- **The same answer whether an email is known or not**, and the lock after five wrong passwords, as today.
- **Accounts off:** who is signed in to a workspace goes on working. Nobody can sign in anew. So it has two copies, and `/auth/*` its own limit.

## What changes for those who exist

Old passwords of workspaces are not taken over: one person can have several, and choosing one would be a guess. A person sets one with "Forgot
password", or uses Google, and finds all their workspaces in the list. A command fills the index from the workspaces there are. The old sign-in of a
workspace stays behind a setting until that is done, and then goes.

## Steps

| # | What | Done when |
|---|---|---|
| 1 | metap answers OpenID Connect, and has a connection of the deployment | A test signs in from one service to another. What exists, such as waap, behaves as before |
| 2 | `accounts` with email and password, the index, and the list | Signing in at the base address, choosing, being in |
| 3 | Pages, signing up, invitations, and the menu to change workspace | e2e: sign up, make a workspace, invite, accept, change |
| 4 | Google | The same with a mock of Google in tests. With the real one, once there is a client |
| 5 | Deployment, moving, and the old sign-in off | `dev-check` and e2e, and numbers for 100 sign-ins at once |

## Not in this

One account for several products, signing out everywhere at once, Facebook or Apple, and accounts of buyers.

## Acceptance

| # | Criterion |
|---|---|
| 1 | The base address asks for no address of a workspace |
| 2 | Google and a password with the same proven email are one account |
| 3 | A code for `acme` is refused by another workspace, a second time, after 60 seconds, and in another browser |
| 4 | A person who is no member gets no session, even when the index says they are |
| 5 | A removed member cannot get in, also with a session at the base address |
| 6 | Google with an email that it does not vouch for opens no existing account |
| 7 | With `accounts` off, a signed-in person can still work in a workspace |

## What the owner has to do

A client in the Google Cloud console with the one address `https://<base domain>/auth/sso/callback`. It is not needed before step 4.
