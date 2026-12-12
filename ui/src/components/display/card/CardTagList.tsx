import React from 'react';
import { Link } from 'react-router-dom';
import { Tag, Tooltip } from 'antd';
import {
  CARD_LAYOUT,
  CARD_MORE_LABEL,
  CARD_MORE_TEXT,
  TAG_CLASS,
  KEYBOARD_TOOLTIP_TRIGGER,
  TOOLTIP_TEXT_BUTTON,
} from '../../../constants';

interface CardTagListProps {
  tags: string[];
  max?: number;
  /** Where each shown tag links, by its index; a click on one never reaches the card or row. */
  linkOf?: (index: number) => string;
  /** How many there are in all, when `tags` holds only the first ones. */
  total?: number;
}

const stopClick = (event: React.MouseEvent) => event.stopPropagation();
const LINK_STYLE: React.CSSProperties = { display: 'inline-flex', minWidth: 0 };

// The first `max` tags, then one "+N" pill whose tooltip lists the rest.
const CardTagList: React.FC<CardTagListProps> = ({
  tags,
  max = CARD_LAYOUT.MAX_TARGET_TAGS,
  linkOf,
  total = tags.length,
}) => {
  const hidden = tags.slice(max);
  const leftOut = total - tags.length;
  const more = [...hidden, ...(leftOut > 0 ? [CARD_MORE_TEXT(leftOut)] : [])].join(', ');

  return (
    <>
      {tags.slice(0, max).map((tag, index) => {
        const pill = (
          <Tag
            key={tag}
            className={`${TAG_CLASS.XSMALL} ${TAG_CLASS.AS_IS} ${TAG_CLASS.TRUNCATE}`}
            title={tag}
          >
            {tag}
          </Tag>
        );
        return linkOf ? (
          <Link key={tag} to={linkOf(index)} onClick={stopClick} style={LINK_STYLE}>
            {pill}
          </Link>
        ) : (
          pill
        );
      })}
      {more ? (
        <Tooltip title={more} trigger={KEYBOARD_TOOLTIP_TRIGGER}>
          <button
            type="button"
            aria-label={more}
            style={{ ...TOOLTIP_TEXT_BUTTON, display: 'inline-flex' }}
          >
            <Tag className={`${TAG_CLASS.XSMALL} ${TAG_CLASS.AS_IS}`}>
              {CARD_MORE_LABEL(hidden.length + leftOut)}
            </Tag>
          </button>
        </Tooltip>
      ) : null}
    </>
  );
};

export default CardTagList;
