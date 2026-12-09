import type {ComponentPropsWithoutRef} from 'react';
import type {ExtraProps} from 'react-markdown';
import {Prism as SyntaxHighlighter} from 'react-syntax-highlighter';
import './articleCode.sass';

export default function ArticleCode({children, className, node: _node, ...props}: ComponentPropsWithoutRef<'code'> & ExtraProps) {
    const language = /(?:^|\s)language-([^\s]+)/.exec(className ?? '')?.[1];
    if (!language) return <code {...props} className={className}>{children}</code>;
    return <SyntaxHighlighter language={language} PreTag="div" className="articleCode"
        codeTagProps={{className}} useInlineStyles={false}>
        {String(children).replace(/\n$/, '')}
    </SyntaxHighlighter>;
}
