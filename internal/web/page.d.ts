// Nomes globais da pagina, usados so pelo verificador de tipos; nao vai para o binario.

// highlight.js, carregado por vendor/highlight.min.js
declare const hljs: {
  highlight(code: string, options: {language: string}): {value: string};
};

interface Element {
  // Troca so o que mudou no conteudo; definido no app.js
  html: string;
  closest(selectors: string): HTMLElement | null;
}

// A tela so busca elementos HTML, nunca SVG
interface ParentNode {
  querySelector(selectors: string): HTMLElement | null;
  querySelectorAll(selectors: string): NodeListOf<HTMLElement>;
}
