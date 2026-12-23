package domain

import (
	"fmt"
	"time"

	"github.com/tuannm99/podzone/internal/auth/domain/entity"
)

// These mails contain only fixed text: a name or username chosen by somebody
// else could be used to send a misleading message from Podzone.
//
// The token is in the URL fragment, which browsers do not send to servers.

func verifyEmailMail(appURL, token string) entity.Mail {
	return entity.Mail{
		Subject: "Confirm your email for Podzone",
		Body: fmt.Sprintf(`Confirm that this is the email of your Podzone account:

%s/verify-email#token=%s

The link works once, for %s. You need to be signed in to use it.

If you did not create a Podzone account, ignore this email.
`, appURL, token, duration(verifyEmailTTL)),
	}
}

func firstPasswordMail(appURL, token string, ttl time.Duration) entity.Mail {
	return entity.Mail{
		Subject: "You have been invited to Podzone",
		Body: fmt.Sprintf(`Somebody added you to a workspace on Podzone. Choose a username and a password to open it:

%s/reset-password#new=1&token=%s

The link works once, for %s. After that, use "Forgot password" on the sign-in page to get a new one.

If this address is a Google account, you can sign in with Google instead.
`, appURL, token, duration(ttl)),
	}
}

func resetPasswordMail(appURL, token string, ttl time.Duration) entity.Mail {
	return entity.Mail{
		Subject: "Reset your Podzone password",
		Body: fmt.Sprintf(`Choose a new password for your Podzone account:

%s/reset-password#token=%s

The link works once, for %s. Every device that is signed in now will have to sign in again.

If you did not ask for this, ignore this email. Your password stays the same.
`, appURL, token, duration(ttl)),
	}
}

func googleAccountMail(appURL string) entity.Mail {
	return entity.Mail{
		Subject: "Sign in to Podzone with Google",
		Body: fmt.Sprintf(`Your Podzone account has no password. Choose "Sign in with Google" here:

%s/login

If you did not ask for this, ignore this email.
`, appURL),
	}
}

func duration(d time.Duration) string {
	hours := int(d.Hours())
	switch {
	case hours == 1:
		return "1 hour"
	case hours <= 24:
		return fmt.Sprintf("%d hours", hours)
	default:
		return fmt.Sprintf("%d days", hours/24)
	}
}
