import { expect, it } from "vitest";
import { originOf, toAddress } from "./address";

it("reads the address of a workspace", () => {
  expect(toAddress(" Acme ", "podzone.test")).toBe("acme");
  expect(toAddress("https://acme-2.podzone.test:5180/login", "podzone.test")).toBe("acme-2");
  // It must stay one name, as the design is sent there.
  expect(toAddress("evil.test", "podzone.test")).toBe("");
  expect(toAddress("a@b", "podzone.test")).toBe("");
  expect(toAddress("", "podzone.test")).toBe("");
});

it("keeps the port", () => {
  const here = { protocol: "http:", port: "5180" } as Location;
  expect(originOf("acme.localhost", here)).toBe("http://acme.localhost:5180");
});
