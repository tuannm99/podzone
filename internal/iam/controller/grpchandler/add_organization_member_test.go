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

func TestAddOrganizationMember_NeedsBothPermissions(t *testing.T) {
	denied := iamentity.ErrPermissionDenied
	for name, tc := range map[string]struct {
		organization, platform error
		code                   codes.Code
	}{
		"both":                        {},
		"organization root only":      {platform: denied, code: codes.PermissionDenied},
		"platform administrator only": {organization: denied, code: codes.PermissionDenied},
	} {
		t.Run(name, func(t *testing.T) {
			commands := iammocks.NewMockIAMCommandUsecase(t)
			queries := iammocks.NewMockIAMQueryUsecase(t)
			audit := iamoutputmocks.NewMockAuditLogRepository(t)
			// A refused call must not reach the directory: its answer tells whether
			// the id exists.
			directory := iamoutputmocks.NewMockUserDirectory(t)
			queries.EXPECT().RequireOrganizationPermission(mock.Anything, "o1", uint(7), "organization:manage_members").
				Return(tc.organization)
			if tc.organization == nil {
				queries.EXPECT().RequirePlatformPermission(mock.Anything, uint(7), "platform:manage_roles").
					Return(tc.platform)
			}
			if tc.code == codes.OK {
				directory.EXPECT().GetByID(mock.Anything, uint(9)).Return(&iamentity.User{ID: 9}, nil)
				commands.EXPECT().AddOrganizationMember(mock.Anything, "o1", uint(9), "organization_member").Return(nil)
				audit.EXPECT().Create(mock.Anything, mock.Anything).Return(nil)
			}

			srv := NewIAMCommandServer(commands, queries, audit, directory, testIAMServerCfg)
			_, err := srv.AddOrganizationMember(authContextForIAMUser(t, 7), &pbiamv1.AddOrganizationMemberRequest{
				OrgId: "o1", UserId: 9, RoleName: "organization_member",
			})
			require.Equal(t, tc.code, status.Code(err))
		})
	}
}
