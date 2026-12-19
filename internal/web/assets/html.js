// @ts-check
// Modelos da tela: o htm traduz o texto do modelo para elementos do Preact, sem etapa de
// compilacao. Unico arquivo que conhece o htm.
import {h} from "preact";
import htm from "htm";

/** Monta elementos do Preact a partir de um modelo em texto. */
export const html = htm.bind(h);
