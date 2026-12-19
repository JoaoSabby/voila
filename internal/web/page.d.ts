// Nomes globais da pagina, usados so pelo verificador de tipos; nao vai para o binario.

// highlight.js, carregado por vendor/highlight.min.js
declare const hljs: {
  highlight(code: string, options: {language: string}): {value: string};
};

interface Element {
  closest(selectors: string): HTMLElement | null;
}

// A tela so busca elementos HTML, nunca SVG
interface ParentNode {
  querySelector(selectors: string): HTMLElement | null;
  querySelectorAll(selectors: string): NodeListOf<HTMLElement>;
}

// Bibliotecas da pagina em assets/vendor, resolvidas pelo importmap do index.html. Os tipos
// cobrem so o que a tela usa
declare module "preact" {
  export function h(type: any, props: any, ...children: any[]): any;
  export function render(vnode: any, parent: Element): void;
  export const Component: any;
}
declare module "preact/hooks" {
  export function useRef<T>(initial: T): {current: T};
  export function useLayoutEffect(effect: () => void | (() => void), deps?: unknown[]): void;
}
declare module "@preact/signals" {
  export interface Signal<T> { value: T; peek(): T; }
  export interface ReadonlySignal<T> { readonly value: T; peek(): T; }
  export function signal<T>(value: T): Signal<T>;
  export function computed<T>(fn: () => T): ReadonlySignal<T>;
  export function effect(fn: () => void | (() => void)): () => void;
}
declare module "htm" {
  const htm: {bind(h: any): (strings: TemplateStringsArray, ...values: any[]) => any};
  export default htm;
}
