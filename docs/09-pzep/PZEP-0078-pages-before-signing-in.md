# PZEP-0078: The pages before signing in

## Status

Implemented, 2026-12-27.

## Requirement source

- The owner, 2026-12-27: look at the design of the pages to sign in and to sign up, they are ugly.

## What was wrong

- **Nothing said what Podzone is.** A narrow form stood at the top of a white page.
- **The pages were not one family.** Their forms had three widths, and that of the sign-in changed with its content. The pages for a new
  password and for an invitation had no name of the product and no choice of language, and on a phone they touched the edge.
- **One did not know where one was.** The sign-in did not name the workspace, and had no way to another one.
- **Rules came late.** The length of a password was told after sending, in English on a Vietnamese page. Gray buttons did not say what
  they waited for.
- **Dead ends.** After "we sent a link" one could not correct the email, and an old link had only a small way on.
- **Password managers** saw no form at the sign-in.

## Decisions

1. **One frame for all of them**, `AuthLayout` and `AuthPanel` in `platform-ui`: a picture of the product at the left, the form at the
   right, always at the same height, 24 rem wide. On a phone only the mark and the form stay.
2. **The picture is a shirt as the design editor shows it.** It is drawn in `web/src/pages/ShirtInWork.tsx`, so there is no file to load.
3. **The sign-in shows the address of the workspace**, and a link to another one. The name would need a new public answer of the server.
4. **Buttons can always be pressed** and then say what is missing. The browser checks required fields, the length of the password and the
   letters of the address, before the server does.
5. **Each end has a next step**: correct the email or send again, sign up again.
6. **What is general is in the shared packages**: `PasswordInput`, which can show what is typed, and buttons inside of an `Input`.

7. **Signing in goes back to the page that was asked for.** Only a path of the same site is accepted.
8. **Errors stand below their fields**, the first one gets the focus, and they go away while one types. The fields have letters of 16 pixels on
   a phone, or Safari zooms in.

## Risks

- Other apps on `platform-ui` get the new width, title and margins of `LoginForm` and the account pages with their next update.
- Messages of the browser about a field are in the language of the browser, not in that of the page.
