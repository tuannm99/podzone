package grpchandler

import (
	"errors"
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

func TestAddTenantMemberByIdentity(t *testing.T) {
	user := &iamentity.User{ID: 9}
	// The directory mock fails the test on any lookup that is not expected, so
	// an email can never reach the username lookup.
	cases := map[string]struct {
		identity  string
		directory func(*iamoutputmocks.MockUserDirectory)
		created   bool
		code      codes.Code
	}{
		"email uses the email lookup only": {
			identity: " bob@x.io ",
			directory: func(d *iamoutputmocks.MockUserDirectory) {
				d.EXPECT().EnsureByEmail(mock.Anything, "bob@x.io").Return(user, true, nil)
			},
			created: true,
		},
		"username": {
			identity: "bob",
			directory: func(d *iamoutputmocks.MockUserDirectory) {
				d.EXPECT().GetByIdentity(mock.Anything, "bob").Return(user, nil)
			},
		},
		"unknown username": {
			identity: "bob",
			directory: func(d *iamoutputmocks.MockUserDirectory) {
				d.EXPECT().GetByIdentity(mock.Anything, "bob").Return(nil, iamentity.ErrUserNotFound)
			},
			code: codes.NotFound,
		},
		"auth unavailable": {
			identity: "bob@x.io",
			directory: func(d *iamoutputmocks.MockUserDirectory) {
				d.EXPECT().EnsureByEmail(mock.Anything, "bob@x.io").Return(nil, false, errors.New("down"))
			},
			code: codes.Internal,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			commands := iammocks.NewMockIAMCommandUsecase(t)
			queries := iammocks.NewMockIAMQueryUsecase(t)
			audit := iamoutputmocks.NewMockAuditLogRepository(t)
			directory := iamoutputmocks.NewMockUserDirectory(t)
			queries.EXPECT().RequirePermission(mock.Anything, "t1", uint(7), "tenant:manage_members").Return(nil)
			tc.directory(directory)
			if tc.code == codes.OK {
				commands.EXPECT().AddNewMember(mock.Anything, "t1", uint(9), "tenant_viewer").Return(nil)
				audit.EXPECT().Create(mock.Anything, mock.Anything).Return(nil)
			}

			srv := NewIAMCommandServer(commands, queries, audit, directory, testIAMServerCfg)
			res, err := srv.AddTenantMemberByIdentity(
				authContextForIAMUser(t, 7),
				&pbiamv1.AddTenantMemberByIdentityRequest{
					TenantId: "t1", Identity: tc.identity, RoleName: "tenant_viewer",
				},
			)
			require.Equal(t, tc.code, status.Code(err))
			if tc.code == codes.OK {
				require.Equal(t, uint64(9), res.UserId)
				require.Equal(t, tc.created, res.CreatedUser)
			}
		})
	}
}
