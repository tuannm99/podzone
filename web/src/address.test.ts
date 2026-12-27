import { expect, test } from "vitest";
import { atHost, pathAfterLogin, toAddress } from "./address";

test.each([
  ["acme", "acme"],
  [" Acme Shop ", "acme-shop"],
  ["Đồ Gỗ Việt", "do-go-viet"],
  ["acme.localhost", "acme"],
  ["http://acme.localhost:5180/login", "acme"],
  ["--", ""],
])("the address of %j is %j", (typed, address) => {
  expect(toAddress(typed, "localhost")).toBe(address);
});

test("a workspace is opened with the port and the protocol of this page", () => {
  const dev = { protocol: "http:", port: "5180" } as Location;
  expect(atHost("acme.localhost", "/login", dev)).toBe("http://acme.localhost:5180/login");
  const live = { protocol: "https:", port: "" } as Location;
  expect(atHost("acme.podzone.example", "/", live)).toBe("https://acme.podzone.example/");
});

test.each([
  ["/records/pod.orders?q=1", "/records/pod.orders?q=1"],
  ["/editor/?design=1", "/editor/?design=1"],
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
