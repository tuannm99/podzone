export const environment = {
  production: false,
  apiBaseUrl: 'http://localhost:8080',
  // Through APISIX, which limits what the public can call.
  edgeApiUrl: 'http://localhost:9080/api',
  onboardingApiUrl: 'http://localhost:8800',
  graphqlApiUrl: 'http://localhost:9080/backoffice/graphql',
};
