// Pone en el boton grande la descarga del sistema de quien visita. Sin esto, el boton
// lleva a la lista de descargas, que funciona igual.
{
  const boton = document.getElementById("descarga");
  const ua = navigator.userAgent;
  let cual = "";
  if (/Android|iPhone|iPad|CrOS/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1)) cual = "";
  else if (/Windows/.test(ua)) cual = "windows";
  else if (/Macintosh/.test(ua)) cual = "macos";
  else if (/Linux/.test(ua)) cual = "linux";
  const enlace = cual && document.getElementById(cual);
  if (enlace) {
    boton.href = enlace.href;
    boton.title = enlace.querySelector("b").textContent;
    enlace.classList.add("tuyo");
  }
}

// La charola: al tocar una galleta se muerde y dice su sabor; otro toque la deja entera.
{
  const letrero = document.getElementById("sabor");
  for (const galleta of document.querySelectorAll("#charola button")) {
    galleta.addEventListener("click", () => {
      galleta.classList.toggle("mordida");
      letrero.textContent = galleta.getAttribute("aria-label");
    });
  }
}
