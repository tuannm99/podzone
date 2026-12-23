package grpchandler

import (
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	iamentity "github.com/tuannm99/podzone/internal/iam/domain/entity"
	iammocks "github.com/tuannm99/podzone/internal/iam/domain/inputport/mocks"
	iamoutputmocks "github.com/tuannm99/podzone/internal/iam/domain/outputport/mocks"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
)

var verifiedEmailCases = map[string]struct {
	user     iamentity.User
	required bool
	addable  bool
	accepts  bool
}{
	"verified":              {iamentity.User{ID: 9, EmailVerified: true}, true, true, true},
	"nobody owns it yet":    {iamentity.User{ID: 9, Unclaimed: true}, true, true, false},
	"not verified":          {iamentity.User{ID: 9}, true, false, false},
	"check is switched off": {iamentity.User{ID: 9}, false, true, true},
}

func wantCode(ok bool) codes.Code {
	if ok {
		return codes.OK
	}
	return codes.FailedPrecondition
}

func TestAddMemberByEmail_RequiresAnEmailThatReachesItsOwner(t *testing.T) {
	for name, tc := range verifiedEmailCases {
		t.Run(name, func(t *testing.T) {
			commands := iammocks.NewMockIAMCommandUsecase(t)
			queries := iammocks.NewMockIAMQueryUsecase(t)
			audit := iamoutputmocks.NewMockAuditLogRepository(t)
			directory := iamoutputmocks.NewMockUserDirectory(t)
			queries.EXPECT().RequirePermission(mock.Anything, "t1", uint(7), "tenant:manage_members").Return(nil)
			directory.EXPECT().EnsureByEmail(mock.Anything, "bob@x.io").Return(&tc.user, false, nil)
			if tc.addable {
				commands.EXPECT().AddNewMember(mock.Anything, "t1", uint(9), "tenant_viewer").Return(nil)
				audit.EXPECT().Create(mock.Anything, mock.Anything).Return(nil)
			}
			cfg := testIAMServerCfg
			cfg.RequireVerifiedEmail = tc.required
			_, err := NewIAMCommandServer(commands, queries, audit, directory, cfg).AddTenantMemberByIdentity(
				authContextForIAMUser(t, 7),
				&pbiamv1.AddTenantMemberByIdentityRequest{
					TenantId: "t1", Identity: "bob@x.io", RoleName: "tenant_viewer",
				},
			)
			require.Equal(t, wantCode(tc.addable), status.Code(err))
		})
	}
}

func TestAcceptInvite_RequiresAVerifiedEmail(t *testing.T) {
	for name, tc := range verifiedEmailCases {
		t.Run(name, func(t *testing.T) {
			commands := iammocks.NewMockIAMCommandUsecase(t)
			audit := iamoutputmocks.NewMockAuditLogRepository(t)
			directory := iamoutputmocks.NewMockUserDirectory(t)
			tc.user.Email = "bob@x.io"
			directory.EXPECT().GetByID(mock.Anything, uint(9)).Return(&tc.user, nil)
			if tc.accepts {
				commands.EXPECT().AcceptInvite(mock.Anything, "token", uint(9), "bob@x.io").
					Return(&iamentity.Membership{TenantID: "t1", UserID: 9}, nil)
				audit.EXPECT().Create(mock.Anything, mock.Anything).Return(nil)
			}
			cfg := testIAMServerCfg
			cfg.RequireVerifiedEmail = tc.required
			_, err := NewIAMCommandServer(commands, nil, audit, directory, cfg).AcceptTenantInvite(
				authContextForIAMUser(t, 9),
				&pbiamv1.AcceptTenantInviteRequest{InviteToken: "token"},
			)
			require.Equal(t, wantCode(tc.accepts), status.Code(err))
		})
	}
}
