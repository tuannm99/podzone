// The gateway serves the web app and the APIs on the same host.
export const environment = {
  production: true,
  apiBaseUrl: '/api',
  // Through APISIX, which limits what the public can call.
  edgeApiUrl: '/api',
  onboardingApiUrl: '',
  graphqlApiUrl: '/backoffice/graphql',
};
