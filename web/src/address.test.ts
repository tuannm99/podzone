import { expect, test } from "vitest";
import { atHost, isAnotherApp, pathAfterLogin } from "./address";

test("a workspace is opened with the port and the protocol of this page", () => {
  const dev = { protocol: "http:", port: "5180" } as Location;
  expect(atHost("acme.localhost", "/login", dev)).toBe("http://acme.localhost:5180/login");
  const live = { protocol: "https:", port: "" } as Location;
  expect(atHost("acme.podzone.example", "/", live)).toBe("https://acme.podzone.example/");
});

test.each([
  ["/records/pod.orders?q=1", "/records/pod.orders?q=1"],
  ["/editor/?design=1", "/editor/?design=1"],
  [
    "/oauth/authorize?client_id=workspaces&redirect_uri=http%3A%2F%2Facme.localhost%3A5180%2Fauth%2Fwith%2Faccounts%2Fcallback&state=a%2Bb",
    "/oauth/authorize?client_id=workspaces&redirect_uri=http%3A%2F%2Facme.localhost%3A5180%2Fauth%2Fwith%2Faccounts%2Fcallback&state=a%2Bb",
  ],
  [null, "/"],
  ["https://evil.example/", "/"],
  ["//evil.example/", "/"],
  ["/\\evil.example/", "/"],
  ["/\t/evil.example/", "/"],
  ["/login?next=/login", "/"],
  ["javascript:alert(1)", "/"],
])("after the sign-in, next=%j opens %j", (next, path) => {
  expect(pathAfterLogin(next, "https://acme.podzone.example")).toBe(path);
});

test.each([
  ["/editor/?design=1", true],
  ["/oauth/authorize?x=1", true],
  ["/oauthors", false],
  ["/", false],
])("%j leaves this app: %j", (path, leaves) => {
  expect(isAnotherApp(path)).toBe(leaves);
});
