// Run only through compose exec. The browser proxy never exposes fixture controls.
const mode = process.argv[2];
if (!["ok", "fail", "timeout"].includes(mode)) {
  throw new Error("Choose ok, fail or timeout");
}
const response = await fetch("http://127.0.0.1:9000/mode/" + mode, {
  method: "PUT", redirect: "error", signal: AbortSignal.timeout(3000),
});
if (response.status !== 204) throw new Error("Fixture returned HTTP " + response.status);
console.log("Target mode set to " + mode);
