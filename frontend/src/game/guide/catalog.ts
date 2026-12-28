import type { Recipe, RecipePart } from '../craft/types';
import { notes, controls } from './notes';

export type Article = typeof notes[number] & {
  part?: RecipePart;
  recipes: Recipe[];
  uses: string[];
};

export function catalog(recipes: Recipe[]) {
  const pages = new Map<string, Article>(notes.map(note => [note.id, {...note, recipes: [], uses: []}]));
  function item(part: RecipePart) {
    const page: Article = pages.get(part.slug) ?? {
      id: part.slug, title: part.name, group: 'Ремесло', keywords: '', body: '', links: [], recipes: [], uses: [],
    };
    page.title = part.name;
    page.part = part;
    pages.set(part.slug, page);
    return page;
  }
  for (const recipe of recipes) {
    item(recipe.result).recipes.push(recipe);
    for (const ingredient of recipe.ingredients) {
      const uses = item(ingredient).uses;
      if (!uses.includes(recipe.result.slug)) uses.push(recipe.result.slug);
    }
  }
  return pages;
}

const clean = (text: string) => text.toLowerCase().replace(/ё/g, 'е').replace(/[^а-яa-z0-9]+/g, ' ').trim();
const stem = (word: string) => word.replace(/^(.{3,}?)(ами|ями|ым|им|ого|ая|ый|ий|ой|ое|ые|ую|ом|ах|ях|ов|ам|а|я|ы|и|у|е|о|ь)$/, '$1');

function similar(a: string, b: string) {
  if (a.length < 5 || Math.abs(a.length - b.length) > 1) return false;
  let i = 0;
  while (i < a.length && a[i] === b[i]) i++;
  return a.slice(i + Number(a.length >= b.length)) === b.slice(i + Number(b.length >= a.length));
}

export function searchIndex(pages: Map<string, Article>) {
  const index = Array.from(pages.values(), page => {
    const ingredients = page.recipes.flatMap(r => r.ingredients.map(p => p.name));
    const extra = page.id === 'controls' ? controls.flat().join(' ') : '';
    const fields = [page.title, page.keywords, page.group, ingredients.join(' '), page.body+' '+extra];
    return {page, title: clean(page.title), words: fields.map(f => clean(f).split(' ').map(stem))};
  });
  return (query: string) => {
    const phrase = clean(query);
    const terms = phrase.split(' ').filter(t => t && !['как','где','можно','для','мне','в','на','сделать'].includes(t));
    if (!terms.length) return [];
    return index.map(({page,title,words}) => {
      let score = title === phrase ? 100 : title.startsWith(phrase) ? 20 : 0;
      for (const term of terms) {
        const root = stem(term);
        const field = words.findIndex(list => list.some(w => w.startsWith(root)));
        if (field >= 0) score += 12 - field * 2 + Number(words[field].includes(root));
        else if (words[0].some(w => similar(root,w))) score++;
        else return {page, score: 0};
      }
      return {page, score};
    }).filter(hit => hit.score).sort((a,b) => b.score - a.score).map(hit => hit.page);
  };
}
