import { screen, waitFor } from '@testing-library/react';
import type { UserEvent } from '@testing-library/user-event';

type TextMatch = string | RegExp;

// An antd icon is role="img" with its own aria-label, so a Search button's name is "search Search".
const iconTolerantName =
  (label: string) =>
  (name: string): boolean =>
    name === label || name.endsWith(` ${label}`);

export const clickButton = async (user: UserEvent, name: TextMatch): Promise<void> => {
  const matcher = typeof name === 'string' ? iconTolerantName(name) : name;
  await user.click(await screen.findByRole('button', { name: matcher }));
};

/** Opens a list toolbar's collapsed search and pastes the term. */
export const searchList = async (user: UserEvent, placeholder: string, text: string) => {
  await clickButton(user, 'Search');
  await user.click(await screen.findByPlaceholderText(placeholder));
  await user.paste(text);
};

/** Runs a step per item, one at a time, because user-event interactions can't overlap. */
export const inOrder = <TItem>(
  items: readonly TItem[],
  step: (item: TItem) => Promise<unknown>,
): Promise<void> =>
  items.reduce<Promise<void>>(async (previous, item) => {
    await previous;
    await step(item);
  }, Promise.resolve());

/** Pastes into labeled fields, in order. A value replaces what the field held. */
export const fillFields = (
  user: UserEvent,
  fields: Readonly<Record<string, string>>,
): Promise<void> =>
  inOrder(Object.entries(fields), async ([label, value]) => {
    const field = await screen.findByLabelText(label);
    await user.clear(field);
    await user.click(field);
    if (value) await user.paste(value);
  });

const matchesOption = (text: string | null, option: TextMatch): boolean =>
  option instanceof RegExp ? option.test(text ?? '') : text === option;

const visibleOptions = (): HTMLElement[] =>
  Array.from(
    document.querySelectorAll<HTMLElement>(
      '.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option',
    ),
  );

const visibleOption = (option: TextMatch): HTMLElement | undefined =>
  visibleOptions().find((item) => matchesOption(item.textContent, option));

/** Opens the given Select and returns its options' text, in the order they show. */
export const openSelectOptions = async (
  user: UserEvent,
  combobox: HTMLElement,
): Promise<string[]> => {
  await user.click(combobox);
  return waitFor(() => {
    const options = visibleOptions();
    if (options.length === 0) throw new Error("The Select's options aren't open");
    return options.map((option) => option.textContent ?? '');
  });
};

/** Picks an option of the given Select. `search` narrows it first: jsdom virtualizes long lists. */
export const pickSelectOption = async (
  user: UserEvent,
  combobox: HTMLElement,
  option: TextMatch,
  search?: string,
): Promise<void> => {
  if (search) await user.type(combobox, search);
  else await user.click(combobox);
  const match = await waitFor(() => {
    const found = visibleOption(option);
    if (!found) throw new Error(`Option "${String(option)}" isn't open`);
    return found;
  });
  await user.click(match);
};

const isCombobox = (element: HTMLElement): boolean => element.getAttribute('role') === 'combobox';

/** Opens an antd Select by its form label and picks one option. */
export const selectOption = async (user: UserEvent, label: TextMatch, option: TextMatch) => {
  // A label can also name other elements (a tag group, say), so the combobox is picked out.
  const fields = await screen.findAllByLabelText(label);
  await pickSelectOption(user, fields.find(isCombobox) ?? fields[0], option);
};

/** The open modal, to scope queries (`within`) away from the page behind it. */
export const findDialog = async (name?: TextMatch): Promise<HTMLElement> => {
  if (name !== undefined) return screen.findByRole('dialog', { name });
  // A slide-out panel is a dialog too, and a modal opened over it renders after it.
  const dialogs = await screen.findAllByRole('dialog');
  return dialogs[dialogs.length - 1];
};
