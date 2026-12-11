// `navigator.clipboard` only exists in secure contexts (https or localhost).
// Kubewall is often reached over plain http on a LAN address, so fall back to
// the legacy textarea + execCommand path there.
const legacyCopy = (text: string) => {
  const textarea = document.createElement("textarea");
  textarea.value = text;
  textarea.setAttribute("readonly", "");
  textarea.style.position = "fixed";
  textarea.style.top = "0";
  textarea.style.left = "0";
  textarea.style.opacity = "0";
  document.body.appendChild(textarea);
  textarea.select();

  let copied = false;
  try {
    copied = document.execCommand("copy");
  } catch {
    copied = false;
  }
  document.body.removeChild(textarea);
  return copied;
};

const copyTextToClipboard = async (text: string) => {
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Permission denied — try the legacy path before giving up.
    }
  }
  return legacyCopy(text);
};

export {
  copyTextToClipboard
};